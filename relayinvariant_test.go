package relayinvariant

import (
	"encoding/json"
	"strings"
	"testing"
)

func parse(t *testing.T, s string) Snapshot {
	t.Helper()
	v, e := Parse([]byte(s))
	if e != nil {
		t.Fatal(e)
	}
	return v
}
func comparison(t *testing.T, a, b string) Report {
	t.Helper()
	r, e := Compare([]Snapshot{parse(t, a), parse(t, b)}, Options{})
	if e != nil {
		t.Fatal(e)
	}
	return r
}

func TestNumberEquivalence(t *testing.T) {
	for _, pair := range [][2]string{{"1", "1.00"}, {"0", "-0.0e100"}, {"19.9", "19.90"}, {"100", "1e+2"}, {"0.0010", "1e-3"}, {"-10", "-1e1"}, {"1e99999999999999999999999999999", "10e99999999999999999999999999998"}, {"1e-99999999999999999999999999999", "0.1e-99999999999999999999999999998"}} {
		t.Run(pair[0]+"/"+pair[1], func(t *testing.T) {
			r := comparison(t, pair[0], pair[1])
			if r.FirstChangedStage != nil || !r.EndMatchesStart {
				t.Fatalf("%+v", r)
			}
		})
	}
}
func TestExactDifferences(t *testing.T) {
	for _, pair := range [][2]string{{"9007199254740993", "9007199254740992"}, {"1e400", "0"}, {"1e-400", "0"}, {"0.1234567890123456789", "0.12345678901234568"}, {"-1", "1"}} {
		if r := comparison(t, pair[0], pair[1]); r.FirstChangedStage == nil || r.EndMatchesStart || r.Transitions[0].Findings[0].Code != "number-changed" {
			t.Fatalf("%v: %+v", pair, r)
		}
	}
}
func TestSemanticJSON(t *testing.T) {
	r := comparison(t, `{"b":[true,null],"a":"\uD83D\uDE00"}`, `{"a":"😀","b":[true,null]}`)
	if r.FirstChangedStage != nil {
		t.Fatal(r)
	}
}
func TestAmbiguousAndMalformed(t *testing.T) {
	for _, bad := range []string{`{"a":1,"\u0061":2}`, `{"a":{"b":1,"b":2}}`, `"\uD800"`, `"\uDC00"`, `"\uD800\u1234"`, `"\uZZZZ"`, `"\uD800\\uDC00"`, `{"x":1,}`, `[1,]`, `1 2`, `NaN`, `01`, `+`, `"unterminated`, "", string([]byte{0xff}), strings.Repeat("[", MaxDepth+1) + "0" + strings.Repeat("]", MaxDepth+1), strings.Repeat("9", MaxNumberBytes+1)} {
		if _, e := Parse([]byte(bad)); e == nil {
			t.Fatalf("accepted %q", bad[:min(30, len(bad))])
		}
	}
}
func TestEscapedBackslash(t *testing.T) {
	if _, e := Parse([]byte(`"\\uD800"`)); e != nil {
		t.Fatal(e)
	}
}
func TestLocationsAndTypes(t *testing.T) {
	r := comparison(t, `{"a/b":{"~x":[null,true,"a",1]},"gone":null}`, `{"a/b":{"~x":["null",false,"b",2,3]},"new":null}`)
	want := []string{"/a~1b/~0x/0:type-changed", "/a~1b/~0x/1:boolean-changed", "/a~1b/~0x/2:string-changed", "/a~1b/~0x/3:number-changed", "/a~1b/~0x/4:added", "/gone:removed", "/new:added"}
	for i, f := range r.Transitions[0].Findings {
		if *f.Path+":"+f.Code != want[i] {
			t.Fatalf("%+v", f)
		}
	}
	if len(r.Transitions[0].Findings) != len(want) {
		t.Fatal(r)
	}
}
func TestMultiHopRestoration(t *testing.T) {
	r, e := Compare([]Snapshot{parse(t, `{"id":123}`), parse(t, `{"id":124}`), parse(t, `{"id":123}`)}, Options{})
	if e != nil || !r.EndMatchesStart || r.FirstChangedStage == nil || *r.FirstChangedStage != 1 || len(r.Transitions[1].Findings) != 1 {
		t.Fatalf("%+v %v", r, e)
	}
}
func TestProtect(t *testing.T) {
	a := parse(t, `{"id":[{"a/b":1}],"extra":1}`)
	b := parse(t, `{"id":[{"a/b":1}],"extra":2}`)
	c := parse(t, `{"id":null}`)
	r, e := Compare([]Snapshot{a, b, c}, Options{Protect: []string{"/id/0/a~1b"}})
	if e != nil || r.FirstChangedStage == nil || *r.FirstChangedStage != 2 || r.Transitions[1].Findings[0].Code != "removed" {
		t.Fatalf("%+v %v", r, e)
	}
	for _, p := range [][]string{{"id"}, {"/id/00"}, {"/id/+0"}, {"/id/~2"}, {"/missing"}, {"/id", "/id/0"}, {"/id", "/id"}} {
		if _, e := Compare([]Snapshot{a, b}, Options{Protect: p}); e == nil {
			t.Fatalf("accepted %v", p)
		}
	}
}
func TestPrivacyAndCap(t *testing.T) {
	a := parse(t, `{"secret-key":"old-secret"}`)
	b := parse(t, `{"secret-key":"new-secret"}`)
	r, e := Compare([]Snapshot{a, b}, Options{RedactPaths: true})
	if e != nil {
		t.Fatal(e)
	}
	j, _ := json.Marshal(r)
	if strings.Contains(string(j), "secret") || !r.Transitions[0].Findings[0].PathOmitted {
		t.Fatal(string(j))
	}
	x := parse(t, "{"+`"`+strings.Repeat("a", 1025)+`":0}`)
	y := parse(t, `{}`)
	r, e = Compare([]Snapshot{x, y}, Options{})
	if e != nil || !r.Transitions[0].Findings[0].PathOmitted {
		t.Fatal(r, e)
	}
	oldArr := "[" + strings.Repeat("0,", MaxFindings) + "0]"
	newArr := "[" + strings.Repeat("1,", MaxFindings) + "1]"
	r = comparison(t, oldArr, newArr)
	if len(r.Transitions[0].Findings) != MaxFindings || !r.Transitions[0].Truncated {
		t.Fatal("wrong cap")
	}
}
func TestInvalidSnapshot(t *testing.T) {
	if _, e := Compare([]Snapshot{{}, parse(t, "null")}, Options{}); e == nil {
		t.Fatal("accepted invalid snapshot")
	}
}
func FuzzParseAndCompare(f *testing.F) {
	for _, s := range []string{`{"x":1}`, `"\uD83D\uDE00"`, `[null,4e200]`, `{"x":1,"x":2}`} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, s string) {
		v, err := Parse([]byte(s))
		if err != nil {
			return
		}
		r, e := Compare([]Snapshot{v, v}, Options{})
		if e != nil || r.FirstChangedStage != nil || !r.EndMatchesStart {
			t.Fatal("snapshot differs from itself")
		}
	})
}

func TestMappedContract(t *testing.T) {
	m, e := ParseContract([]byte(`{"version":1,"fields":[["/id","/data/id","/accountId"],["/value","/data/amount","/amount"]]}`))
	if e != nil {
		t.Fatal(e)
	}
	stages := []Snapshot{parse(t, `{"id":9007199254740993,"value":10.00}`), parse(t, `{"data":{"id":9007199254740993,"amount":1e1},"ignored":1}`), parse(t, `{"accountId":9007199254740992,"amount":10}`)}
	r, e := Compare(stages, Options{Mappings: m})
	if e != nil || r.FirstChangedStage == nil || *r.FirstChangedStage != 2 || len(r.Transitions[1].Findings) != 1 {
		t.Fatal(r, e)
	}
	f := r.Transitions[1].Findings[0]
	if f.Field != 1 || *f.Path != "/accountId" || f.Code != "number-changed" {
		t.Fatal(f)
	}
	if _, e := Compare(stages, Options{Mappings: m, Protect: []string{"/id"}}); e == nil {
		t.Fatal("ambiguous selection")
	}
	if _, e := Compare(stages, Options{Mappings: [][]string{{"/id", "/data/id"}}}); e == nil {
		t.Fatal("wrong stage count")
	}
	for _, s := range []string{`{"version":[],"fields":[]}`, `{"version":2,"fields":[["",""]]}`, `{"version":1,"fields":[]}`, `{"version":1,"fields":[["",42]]}`, `{"version":1,"fields":[["",""]],"unused":true}`} {
		if _, e := ParseContract([]byte(s)); e == nil {
			t.Fatal("accepted invalid contract", s)
		}
	}
}

func TestReportPathBoundaryAndDescendants(t *testing.T) {
	// Escaping ~ and / increases the byte length of the JSON pointer.
	key := strings.Repeat("/", 511) + "a"
	encoded := "/" + strings.Repeat("~1", 511) + "a"
	for _, tc := range []struct {
		key      string
		nested   bool
		wantPath string
	}{
		{key, false, encoded},
		{key + "b", false, ""},
		{key, true, ""},
		{strings.Repeat("雪", 341), false, "/" + strings.Repeat("雪", 341)},
		{strings.Repeat("雪", 342), false, ""},
	} {
		a, b := "true", "false"
		if tc.nested {
			a, b = "["+a+"]", "["+b+"]"
		}
		r := comparison(t, `{"`+tc.key+`":`+a+`}`, `{"`+tc.key+`":`+b+`}`)
		f := r.Transitions[0].Findings[0]
		if f.Code != "boolean-changed" || r.EndMatchesStart || r.FirstChangedStage == nil {
			t.Fatal("incorrect comparison")
		}
		if tc.wantPath == "" {
			if f.Path != nil || !f.PathOmitted {
				t.Fatal("oversized descendant path must be omitted")
			}
		} else if f.Path == nil || *f.Path != tc.wantPath || f.PathOmitted {
			t.Fatal("path within byte limit should be retained")
		}
	}
}

func BenchmarkCompareLongPath(b *testing.B) {
	key := strings.Repeat("a", 32768)
	prefix := `{"` + key + `":[` + strings.Repeat("true,", 2999)
	a, err := Parse([]byte(prefix + "true]}"))
	if err != nil {
		b.Fatal(err)
	}
	z, err := Parse([]byte(prefix + "false]}"))
	if err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		r, err := Compare([]Snapshot{a, z}, Options{})
		if err != nil || !r.Transitions[0].Findings[0].PathOmitted {
			b.Fatal("incorrect long path report")
		}
	}
}

func TestOversizedProtectRejectedBeforeMappingExpansion(t *testing.T) {
	stages := []Snapshot{parse(t, `{}`), parse(t, `{}`)}
	opts := Options{Protect: make([]string, MaxProtectedFields+1)}
	allocs := testing.AllocsPerRun(10, func() {
		if _, err := Compare(stages, opts); err == nil || err.Error() != "too many protected fields" {
			t.Fatalf("expected protected field limit error, got %v", err)
		}
	})
	// The rejected input should not allocate one mapping slice per pointer.
	if allocs > 10 {
		t.Fatalf("oversized protect allocated %.0f objects before rejection", allocs)
	}
}

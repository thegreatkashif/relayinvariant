// Package relayinvariant locates semantic changes in ordered JSON handoff snapshots.
package relayinvariant

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/big"
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"
)

const MaxBytes = 16 << 20
const MaxDepth = 128
const MaxFindings = 1000
const MaxNumberBytes = 4096
const MaxProtectedFields = 128

const maxReportPathBytes = 1024

// This sentinel cannot be a valid JSON Pointer, which starts with / or is empty.
const omittedPath = "<path omitted>"

// Snapshot is an immutable, strictly parsed JSON value.
type Snapshot struct {
	value any
	valid bool
}

// Parse rejects ambiguous inputs instead of silently losing information.
func Parse(data []byte) (Snapshot, error) {
	if len(data) > MaxBytes {
		return Snapshot{}, errors.New("snapshot exceeds size limit")
	}
	if !utf8.Valid(data) {
		return Snapshot{}, errors.New("invalid UTF-8")
	}
	if err := validEscapes(data); err != nil {
		return Snapshot{}, err
	}
	d := json.NewDecoder(bytes.NewReader(data))
	d.UseNumber()
	v, err := readValue(d, 0)
	if err != nil {
		return Snapshot{}, err
	}
	if _, err := d.Token(); err != io.EOF {
		return Snapshot{}, errors.New("trailing or malformed JSON")
	}
	return Snapshot{value: v, valid: true}, nil
}

// encoding/json replaces lone escaped surrogates; detect them before decoding.
func validEscapes(data []byte) error {
	in := false
	for i := 0; i < len(data); i++ {
		b := data[i]
		if !in {
			if b == '"' {
				in = true
			}
			continue
		}
		if b == '"' {
			in = false
			continue
		}
		if b != '\\' {
			continue
		}
		i++
		if i >= len(data) {
			return errors.New("invalid string escape")
		}
		if data[i] != 'u' {
			continue
		}
		if i+4 >= len(data) {
			return errors.New("invalid Unicode escape")
		}
		n, err := strconv.ParseUint(string(data[i+1:i+5]), 16, 16)
		if err != nil {
			return errors.New("invalid Unicode escape")
		}
		i += 4
		if n >= 0xD800 && n <= 0xDBFF {
			if i+6 >= len(data) || data[i+1] != '\\' || data[i+2] != 'u' {
				return errors.New("unpaired Unicode surrogate")
			}
			m, err := strconv.ParseUint(string(data[i+3:i+7]), 16, 16)
			if err != nil || m < 0xDC00 || m > 0xDFFF {
				return errors.New("unpaired Unicode surrogate")
			}
			i += 6
		} else if n >= 0xDC00 && n <= 0xDFFF {
			return errors.New("unpaired Unicode surrogate")
		}
	}
	return nil
}

func readValue(d *json.Decoder, depth int) (any, error) {
	if depth > MaxDepth {
		return nil, errors.New("snapshot exceeds nesting limit")
	}
	t, err := d.Token()
	if err != nil {
		return nil, errors.New("malformed JSON")
	}
	switch delim := t.(type) {
	case json.Delim:
		switch delim {
		case '{':
			m := map[string]any{}
			for d.More() {
				k, err := d.Token()
				if err != nil {
					return nil, errors.New("malformed object")
				}
				key, ok := k.(string)
				if !ok {
					return nil, errors.New("malformed object key")
				}
				if _, exists := m[key]; exists {
					return nil, errors.New("duplicate decoded object key")
				}
				v, err := readValue(d, depth+1)
				if err != nil {
					return nil, err
				}
				m[key] = v
			}
			if end, err := d.Token(); err != nil || end != json.Delim('}') {
				return nil, errors.New("malformed object")
			}
			return m, nil
		case '[':
			a := []any{}
			for d.More() {
				v, err := readValue(d, depth+1)
				if err != nil {
					return nil, err
				}
				a = append(a, v)
			}
			if end, err := d.Token(); err != nil || end != json.Delim(']') {
				return nil, errors.New("malformed array")
			}
			return a, nil
		default:
			return nil, errors.New("malformed JSON")
		}
	case json.Number:
		if len(delim) > MaxNumberBytes {
			return nil, errors.New("number token exceeds size limit")
		}
	}
	return t, nil
}

// canonicalNumber represents a decimal by signed significant digits and a
// base-10 exponent without converting to float or allocating exponent-sized data.
func canonicalNumber(n json.Number) string {
	s := string(n)
	negative := strings.HasPrefix(s, "-")
	s = strings.TrimPrefix(s, "-")
	exponent := new(big.Int)
	if i := strings.IndexAny(s, "eE"); i >= 0 {
		exponent.SetString(s[i+1:], 10)
		s = s[:i]
	}
	if i := strings.IndexByte(s, '.'); i >= 0 {
		exponent.Sub(exponent, big.NewInt(int64(len(s)-i-1)))
		s = s[:i] + s[i+1:]
	}
	s = strings.TrimLeft(s, "0")
	if s == "" {
		return "0"
	}
	trimmed := strings.TrimRight(s, "0")
	exponent.Add(exponent, big.NewInt(int64(len(s)-len(trimmed))))
	if negative {
		trimmed = "-" + trimmed
	}
	return trimmed + "e" + exponent.String()
}

func kind(v any) string {
	switch v.(type) {
	case nil:
		return "null"
	case bool:
		return "boolean"
	case string:
		return "string"
	case json.Number:
		return "number"
	case []any:
		return "array"
	case map[string]any:
		return "object"
	}
	panic("unsupported value; use Parse")
}

func child(path, key string) string {
	// Once a path is omitted, every descendant is omitted as well. Check
	// the escaped byte length before constructing any potentially huge string.
	if path == omittedPath || len(key) > maxReportPathBytes-len(path)-1 {
		return omittedPath
	}
	if len(path)+1+len(key)+strings.Count(key, "~")+strings.Count(key, "/") > maxReportPathBytes {
		return omittedPath
	}
	return path + "/" + strings.ReplaceAll(strings.ReplaceAll(key, "~", "~0"), "/", "~1")
}

// Finding never includes data values. Paths are optional because keys may be sensitive.
type Finding struct {
	Field       int     `json:"field,omitempty"`
	Path        *string `json:"path,omitempty"`
	PathOmitted bool    `json:"path_omitted,omitempty"`
	Code        string  `json:"code"`
}
type Transition struct {
	From      int       `json:"from"`
	To        int       `json:"to"`
	Findings  []Finding `json:"findings"`
	Truncated bool      `json:"truncated"`
}
type Report struct {
	Version           int          `json:"version"`
	Stages            int          `json:"stages"`
	FirstChangedStage *int         `json:"first_changed_stage"`
	EndMatchesStart   bool         `json:"end_matches_start"`
	Transitions       []Transition `json:"transitions"`
}
type Options struct {
	// Mappings lists one JSON Pointer per stage for each invariant.
	Mappings    [][]string
	Protect     []string
	RedactPaths bool
}
type collector struct {
	field     int
	findings  []Finding
	truncated bool
	redact    bool
	limit     int
}

func (c *collector) add(path, code string) {
	if len(c.findings) >= c.limit {
		c.truncated = true
		return
	}
	f := Finding{Code: code, Field: c.field}
	if !c.redact && path != omittedPath && len(path) <= maxReportPathBytes {
		f.Path = &path
	} else {
		f.PathOmitted = true
	}
	c.findings = append(c.findings, f)
}
func (c *collector) diff(a, b any, path string) {
	if c.truncated {
		return
	}
	if kind(a) != kind(b) {
		c.add(path, "type-changed")
		return
	}
	switch x := a.(type) {
	case map[string]any:
		y := b.(map[string]any)
		keys := make([]string, 0, len(x)+len(y))
		for k := range x {
			keys = append(keys, k)
		}
		for k := range y {
			if _, ok := x[k]; !ok {
				keys = append(keys, k)
			}
		}
		sort.Strings(keys)
		for _, k := range keys {
			if c.truncated {
				return
			}
			av, ao := x[k]
			bv, bo := y[k]
			p := child(path, k)
			if !ao {
				c.add(p, "added")
			} else if !bo {
				c.add(p, "removed")
			} else {
				c.diff(av, bv, p)
			}
		}
	case []any:
		y := b.([]any)
		n := max(len(x), len(y))
		for i := 0; i < n; i++ {
			if c.truncated {
				return
			}
			p := child(path, strconv.Itoa(i))
			if i >= len(x) {
				c.add(p, "added")
			} else if i >= len(y) {
				c.add(p, "removed")
			} else {
				c.diff(x[i], y[i], p)
			}
		}
	case json.Number:
		if canonicalNumber(x) != canonicalNumber(b.(json.Number)) {
			c.add(path, "number-changed")
		}
	case string:
		if x != b.(string) {
			c.add(path, "string-changed")
		}
	case bool:
		if x != b.(bool) {
			c.add(path, "boolean-changed")
		}
	}
}

func pointer(p string) ([]string, error) {
	if p == "" {
		return nil, nil
	}
	if !strings.HasPrefix(p, "/") {
		return nil, errors.New("protected field must be a JSON Pointer")
	}
	out := strings.Split(p[1:], "/")
	for i, s := range out {
		var b strings.Builder
		for j := 0; j < len(s); j++ {
			if s[j] != '~' {
				b.WriteByte(s[j])
				continue
			}
			j++
			if j >= len(s) {
				return nil, errors.New("invalid JSON Pointer escape")
			}
			switch s[j] {
			case '0':
				b.WriteByte('~')
			case '1':
				b.WriteByte('/')
			default:
				return nil, errors.New("invalid JSON Pointer escape")
			}
		}
		out[i] = b.String()
	}
	return out, nil
}
func lookup(v any, tokens []string) (any, bool) {
	for _, t := range tokens {
		switch x := v.(type) {
		case map[string]any:
			var ok bool
			v, ok = x[t]
			if !ok {
				return nil, false
			}
		case []any:
			if t == "" || (len(t) > 1 && t[0] == '0') {
				return nil, false
			}
			for _, r := range t {
				if r < '0' || r > '9' {
					return nil, false
				}
			}
			n, e := strconv.Atoi(t)
			if e != nil || n >= len(x) {
				return nil, false
			}
			v = x[n]
		default:
			return nil, false
		}
	}
	return v, true
}

// Compare checks consecutive snapshots; the first and final stages are also
// compared to distinguish a transient change from a persistent one. Inputs
// must be values returned by Parse.
func Compare(stages []Snapshot, opts Options) (Report, error) {
	r := Report{Version: 1, Stages: len(stages), Transitions: []Transition{}}
	if len(stages) < 2 || len(stages) > 32 {
		return r, errors.New("require 2 to 32 snapshots")
	}
	for _, s := range stages {
		if !s.valid {
			return r, errors.New("invalid snapshot: use Parse")
		}
	}
	if len(opts.Protect) > 0 && len(opts.Mappings) > 0 {
		return r, errors.New("protect and contract are mutually exclusive")
	}
	if len(opts.Protect) > MaxProtectedFields || len(opts.Mappings) > MaxProtectedFields {
		return r, errors.New("too many protected fields")
	}
	mappings := opts.Mappings
	if len(mappings) == 0 {
		paths := opts.Protect
		if len(paths) == 0 {
			paths = []string{""}
		}
		mappings = make([][]string, len(paths))
		for i, p := range paths {
			mappings[i] = make([]string, len(stages))
			for j := range stages {
				mappings[i][j] = p
			}
		}
	}
	tokens := make([][][]string, len(mappings))
	for i, row := range mappings {
		if len(row) != len(stages) {
			return r, fmt.Errorf("field %d must have one pointer per stage", i+1)
		}
		tokens[i] = make([][]string, len(stages))
		for j, p := range row {
			if !utf8.ValidString(p) || len(p) > 1024 {
				return r, errors.New("invalid or oversized protected pointer")
			}
			var err error
			tokens[i][j], err = pointer(p)
			if err != nil {
				return r, err
			}
		}
		if _, ok := lookup(stages[0].value, tokens[i][0]); !ok {
			return r, fmt.Errorf("protected field %d is absent in initial snapshot", i+1)
		}
	}
	// Reject overlapping scopes within every stage.
	for stage := range stages {
		for i, row := range mappings {
			p := row[stage]
			for j, other := range mappings {
				q := other[stage]
				if i != j && (p == q || p == "" || strings.HasPrefix(q, p+"/")) {
					return r, errors.New("overlapping or duplicate protected fields")
				}
			}
		}
	}
	compare := func(from, to, limit int) collector {
		c := collector{findings: []Finding{}, redact: opts.RedactPaths, limit: limit}
		for i, row := range mappings {
			if c.truncated {
				break
			}
			if len(opts.Mappings) > 0 {
				c.field = i + 1
			}
			av, ao := lookup(stages[from].value, tokens[i][from])
			bv, bo := lookup(stages[to].value, tokens[i][to])
			p := row[to]
			if c.redact {
				p = omittedPath
			}
			if !ao && !bo {
				continue
			}
			if !ao {
				c.add(p, "added")
			} else if !bo {
				c.add(p, "removed")
			} else {
				c.diff(av, bv, p)
			}
		}
		return c
	}
	for i := 1; i < len(stages); i++ {
		c := compare(i-1, i, MaxFindings)
		r.Transitions = append(r.Transitions, Transition{From: i - 1, To: i, Findings: c.findings, Truncated: c.truncated})
		if len(c.findings) > 0 && r.FirstChangedStage == nil {
			n := i
			r.FirstChangedStage = &n
		}
	}
	r.EndMatchesStart = len(compare(0, len(stages)-1, 1).findings) == 0
	return r, nil
}

// ParseContract parses the portable version-1 field mapping format.
// Each row identifies the same invariant using one pointer per stage.
func ParseContract(data []byte) ([][]string, error) {
	if len(data) > 1<<20 {
		return nil, errors.New("contract exceeds 1 MiB")
	}
	doc, e := Parse(data)
	if e != nil {
		return nil, e
	}
	m, ok := doc.value.(map[string]any)
	if !ok || len(m) != 2 {
		return nil, errors.New("expected contract version 1 and fields")
	}
	version, ok := m["version"].(json.Number)
	if !ok || version != json.Number("1") {
		return nil, errors.New("expected contract version 1 and fields")
	}
	rows, ok := m["fields"].([]any)
	if !ok || len(rows) == 0 || len(rows) > MaxProtectedFields {
		return nil, errors.New("contract requires 1 to 128 field mappings")
	}
	mappings := make([][]string, len(rows))
	for i, row := range rows {
		cols, ok := row.([]any)
		if !ok || len(cols) < 2 || len(cols) > 32 {
			return nil, errors.New("mapping requires 2 to 32 pointers")
		}
		for _, col := range cols {
			p, ok := col.(string)
			if !ok {
				return nil, errors.New("mapping pointer must be a string")
			}
			mappings[i] = append(mappings[i], p)
		}
	}
	return mappings, nil
}

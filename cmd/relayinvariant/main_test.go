package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCLI(t *testing.T) {
	p := filepath.Join(t.TempDir(), "one.json")
	if err := os.WriteFile(p, []byte(`{"id":9007199254740993}`), 0600); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		args   []string
		in     string
		code   int
		needle string
	}{
		{[]string{"--json", p, "-"}, `{"id":9007199254740992}`, 1, "number-changed"},
		{[]string{"--json", p, "-"}, `{"id":9007199254740993}`, 0, "end_matches_start"},
		{[]string{"--protect", "/missing", p, "-"}, `{}`, 2, "absent"},
		{[]string{"--redact-paths", p, "-"}, `{}`, 1, "path omitted"},
		{[]string{p, "-"}, `{"id":1,"id":2}`, 2, "duplicate decoded"},
		{[]string{"-", "-"}, `{}`, 2, "only once"},
		{[]string{"version"}, "", 0, "0.1.0"},
		{[]string{"--help"}, "", 0, "Usage:"},
	} {
		var out, err bytes.Buffer
		code := run(tc.args, strings.NewReader(tc.in), &out, &err)
		if code != tc.code || !strings.Contains(out.String()+err.String(), tc.needle) {
			t.Errorf("%v: %d %s %s", tc.args, code, &out, &err)
		}
		if len(tc.args) > 0 && tc.args[0] == "--json" && code < 2 && !json.Valid(out.Bytes()) {
			t.Fatal("invalid JSON output")
		}
	}
}

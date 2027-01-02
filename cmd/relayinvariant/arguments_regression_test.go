package main

import (
	"bytes"
	"strings"
	"testing"
)

type unexpectedStdin struct{ t *testing.T }

func (r unexpectedStdin) Read(_ []byte) (int, error) {
	r.t.Fatal("invalid invocation must be rejected before reading stdin")
	return 0, nil
}

func TestInvalidInvocationDoesNotReadStdin(t *testing.T) {
	excessProtect := []string{}
	for i := 0; i < 129; i++ {
		excessProtect = append(excessProtect, "--protect", "/a")
	}
	excessProtect = append(excessProtect, "-", "absent.json")
	for _, tc := range []struct {
		name string
		args []string
		want string
	}{
		{"duplicate stdin", []string{"-", "-"}, "only once"},
		{"conflicting scopes", []string{"--protect", "/a", "--contract", "absent.json", "-", "absent.json"}, "mutually exclusive"},
		{"too many protected fields", excessProtect, "too many protected fields"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var out, err bytes.Buffer
			code := run(tc.args, unexpectedStdin{t}, &out, &err)
			if code != 2 || !strings.Contains(err.String(), tc.want) || out.Len() != 0 {
				t.Fatalf("code=%d stdout=%q stderr=%q; want usage error containing %q", code, out.String(), err.String(), tc.want)
			}
		})
	}
}

package cli

import (
	"bytes"
	"strings"
	"testing"
)

func TestRun(t *testing.T) {
	for _, c := range []struct {
		name        string
		argv        []string
		exit        int
		out, errOut string // a text that must be there; "" means the stream stays empty
	}{
		{"version", []string{"version"}, 0, "valkey-vm v0.1.0\n", ""},
		{"help", []string{"--help"}, 0, "version", ""},
		{"no command", nil, 2, "", "Usage:"},
		{"unknown command", []string{"nope"}, 2, "", "nope"},
		{"unknown flag", []string{"version", "--nope"}, 2, "", "--nope"},
	} {
		t.Run(c.name, func(t *testing.T) {
			var out, errOut bytes.Buffer
			if got := Run(c.argv, &out, &errOut); got != c.exit {
				t.Errorf("exit %d, want %d", got, c.exit)
			}
			for _, s := range []struct{ name, got, want string }{{"out", out.String(), c.out}, {"errOut", errOut.String(), c.errOut}} {
				if s.want == "" && s.got != "" || !strings.Contains(s.got, s.want) {
					t.Errorf("%s = %q, want %q in it", s.name, s.got, s.want)
				}
			}
		})
	}
}

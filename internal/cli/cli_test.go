package cli

import (
	"bytes"
	"os"
	"path/filepath"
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
		{"version", []string{"version"}, 0, "valkey-vm ", ""},
		{"help", []string{"--help"}, 0, "version", ""},
		{"help of a command", []string{"check", "--help"}, 0, "the cluster file", ""},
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

func TestCheck(t *testing.T) {
	good, err := os.ReadFile("../../examples/ec2.yaml")
	if err != nil {
		t.Fatal(err)
	}
	bad := filepath.Join(t.TempDir(), "bad.yaml")
	text := strings.NewReplacer("shards: 3", "shards: 2", "ami: ami-", "ami: ").Replace(string(good))
	if err := os.WriteFile(bad, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		file string
		exit int
		want string
	}{
		{"../../examples/ec2.yaml", 0, "../../examples/ec2.yaml: ok\n"},
		{bad, 2, bad + ": not a valid cluster file\n  spec.ec2.ami: must be the ID of a machine image, such as ami-0123456789abcdef0\n  spec.shards: must be at least 3\n"},
		{"no-such-file.yaml", 2, "valkey-vm: open no-such-file.yaml: no such file or directory\n"},
	} {
		var out bytes.Buffer
		if got := Run([]string{"check", "-f", c.file}, &out, &out); got != c.exit || out.String() != c.want {
			t.Errorf("%s: exit %d, want %d; %q, want %q", c.file, got, c.exit, out.String(), c.want)
		}
	}
}

package cli

import (
	"bytes"
	"errors"
	"io"
	"strings"
	"testing"
)

type failingReader struct{}

func (failingReader) Read([]byte) (int, error) { return 0, errors.New("read failed") }

func TestRun(t *testing.T) {
	cases := []struct {
		name   string
		args   []string
		stdin  io.Reader
		code   int
		stdout string
		stderr string
	}{
		{"allowed argument", []string{"check", "SELECT 1"}, nil, 0, "allowed", ""},
		{"rejected argument", []string{"check", "DELETE FROM users"}, nil, 1, "", "rejected: DELETE"},
		{"allowed stdin", []string{"check"}, strings.NewReader("SELECT 1\n"), 0, "allowed", ""},
		{"rejected stdin", []string{"check"}, strings.NewReader("DROP TABLE users"), 1, "", "rejected: only"},
		{"empty stdin", []string{"check"}, strings.NewReader(""), 1, "", "no SQL statement"},
		{"stdin failure", []string{"check"}, failingReader{}, 2, "", "read failed"},
		{"no command", nil, nil, 2, "", "Usage"},
		{"unknown command", []string{"nope"}, nil, 2, "", "Usage"},
		{"unquoted SQL", []string{"check", "SELECT", "1"}, nil, 2, "", "Usage"},
		{"unknown flag", []string{"check", "--nope"}, nil, 2, "", "unknown flag"},
		{"help", []string{"check", "--help"}, nil, 0, "Usage", ""},
		{"SQL starting with a comment", []string{"check", "-- users\nSELECT 1"}, nil, 0, "allowed", ""},
		{"SQL starting with an unspaced comment", []string{"check", "--users\nDELETE FROM users"}, nil, 1, "", "rejected: DELETE"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			if code := Run(tc.args, tc.stdin, &stdout, &stderr); code != tc.code {
				t.Errorf("exit code = %d, want %d", code, tc.code)
			}
			assertOutput(t, "stdout", stdout.String(), tc.stdout)
			assertOutput(t, "stderr", stderr.String(), tc.stderr)
		})
	}
}

func assertOutput(t *testing.T, stream, got, want string) {
	t.Helper()
	if want == "" && got != "" {
		t.Errorf("%s = %q, want empty", stream, got)
	}
	if !strings.Contains(got, want) {
		t.Errorf("%s = %q, want it to contain %q", stream, got, want)
	}
}

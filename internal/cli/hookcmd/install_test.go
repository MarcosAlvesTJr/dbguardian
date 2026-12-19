package hookcmd

import "testing"

func TestStablePath(t *testing.T) {
	links := map[string]bool{"/opt/homebrew/bin/dbguardian": true}
	exists := func(path string) bool { return links[path] }
	cases := map[string]string{
		"/opt/homebrew/Cellar/dbguardian/0.1.0/bin/dbguardian": "/opt/homebrew/bin/dbguardian",
		"/opt/homebrew/bin/dbguardian":                         "/opt/homebrew/bin/dbguardian",
		"/usr/local/Cellar/dbguardian/0.1.0/bin/dbguardian":    "/usr/local/Cellar/dbguardian/0.1.0/bin/dbguardian",
		"/Users/me/go/bin/dbguardian":                          "/Users/me/go/bin/dbguardian",
	}
	for exe, want := range cases {
		if got := stablePath(exe, exists); got != want {
			t.Errorf("stablePath(%q) = %q, want %q", exe, got, want)
		}
	}
}

func TestShellQuote(t *testing.T) {
	cases := map[string]string{
		"/opt/homebrew/bin/dbguardian":  "/opt/homebrew/bin/dbguardian",
		"/Users/me/my tools/dbguardian": "'/Users/me/my tools/dbguardian'",
		"/tmp/it's/dbguardian":          `'/tmp/it'\''s/dbguardian'`,
	}
	for in, want := range cases {
		if got := shellQuote(in); got != want {
			t.Errorf("shellQuote(%q) = %q, want %q", in, got, want)
		}
	}
}

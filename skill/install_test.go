package skill

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestInstall(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "skills", "dbguardian")
	path := filepath.Join(dir, "SKILL.md")

	steps := []struct {
		before func()
		want   Status
	}{
		{func() {}, Created},
		{func() {}, Unchanged},
		{func() { os.WriteFile(path, []byte("edited"), 0o644) }, Updated},
	}
	for i, step := range steps {
		step.before()
		got, err := Install(dir)
		if err != nil || got != step.want {
			t.Fatalf("step %d: Install = %v, %v; want %v", i, got, err, step.want)
		}
		if data, _ := os.ReadFile(path); string(data) != string(Markdown) {
			t.Fatalf("step %d: SKILL.md differs from the embedded skill", i)
		}
	}
}

func TestMarkdownHasFrontmatter(t *testing.T) {
	text := string(Markdown)
	if !strings.HasPrefix(text, "---\nname: dbguardian\ndescription: ") {
		t.Errorf("SKILL.md does not start with the name and description frontmatter")
	}
}

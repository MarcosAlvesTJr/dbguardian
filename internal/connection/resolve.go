package connection

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// ResolveError means no connection could be chosen. It lists the names that fit.
type ResolveError struct{ msg string }

func (e ResolveError) Error() string { return e.msg }

// Resolve returns the connection a query uses: explicit when given, otherwise
// the default of the nearest project folder that contains dir.
func Resolve(cfg Config, explicit, dir string) (string, error) {
	if explicit != "" {
		if _, ok := cfg.Connections[explicit]; !ok {
			return "", ResolveError{fmt.Sprintf("unknown connection %q; known connections: %s", explicit, list(cfg.Names()))}
		}
		return explicit, nil
	}

	mapped := ProjectConnections(cfg, dir)
	if len(mapped) == 0 {
		return "", ResolveError{fmt.Sprintf("no connection is mapped to %s; pass --db (known connections: %s)", dir, list(cfg.Names()))}
	}
	for _, name := range mapped {
		if p := cfg.Connections[name]; p.Default && p.Environment != EnvProduction {
			return name, nil
		}
	}
	return "", ResolveError{fmt.Sprintf("this project has no default connection; pass --db with one of: %s", list(mapped))}
}

// ProjectConnections returns the connections mapped to the nearest project
// folder that contains dir. A deeper folder wins over its parents.
func ProjectConnections(cfg Config, dir string) []string {
	dir = canonical(dir)
	best := -1
	var names []string
	for _, name := range cfg.Names() {
		for _, project := range cfg.Connections[name].Projects {
			project = canonical(project)
			if !within(dir, project) {
				continue
			}
			switch depth := len(project); {
			case depth > best:
				best, names = depth, []string{name}
			case depth == best && !slices.Contains(names, name):
				names = append(names, name)
			}
		}
	}
	return names
}

// NormalizeProject turns a project folder given on the command line into the
// absolute path that is stored.
func NormalizeProject(path, cwd string) (string, error) {
	if path == "~" || strings.HasPrefix(path, "~/") {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		path = filepath.Join(home, strings.TrimPrefix(path, "~"))
	}
	if !filepath.IsAbs(path) {
		path = filepath.Join(cwd, path)
	}
	info, err := os.Stat(path)
	if err != nil {
		return "", fmt.Errorf("project folder %s: %w", path, err)
	}
	if !info.IsDir() {
		return "", fmt.Errorf("project folder %s is not a directory", path)
	}
	return canonical(path), nil
}

// canonical resolves symlinks, so /tmp and /private/tmp compare equal on macOS.
// For a path that does not exist, it resolves the nearest folder that does.
func canonical(path string) string {
	path = filepath.Clean(path)
	rest := ""
	for {
		if resolved, err := filepath.EvalSymlinks(path); err == nil {
			return filepath.Join(resolved, rest)
		}
		parent := filepath.Dir(path)
		if parent == path {
			return filepath.Join(path, rest)
		}
		rest = filepath.Join(filepath.Base(path), rest)
		path = parent
	}
}

func within(dir, project string) bool {
	rel, err := filepath.Rel(project, dir)
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

func list(names []string) string {
	if len(names) == 0 {
		return "none"
	}
	return strings.Join(names, ", ")
}

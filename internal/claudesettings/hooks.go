// Package claudesettings edits Claude Code's settings.json.
package claudesettings

import (
	"bytes"
	"encoding/json"
	"fmt"
	"regexp"
)

// hookCommandPattern matches a hook command that runs dbguardian hook, from
// any path, so that installing again replaces the old one.
var hookCommandPattern = regexp.MustCompile(`(^|/|')dbguardian'?\s+hook\s*$`)

// AddHook returns settings with a PreToolUse hook for Bash that runs command.
// It keeps every other setting and hook, and updates the command of an existing
// dbguardian hook instead of adding a second one. changed is false when the
// hook was already there.
func AddHook(settings []byte, command string) (updated []byte, changed bool, err error) {
	root, err := parseObject(settings)
	if err != nil {
		return nil, false, fmt.Errorf("settings: %w", err)
	}
	hooksRaw, ok := root.get("hooks")
	hooks, err := parseObject(hooksRaw)
	if ok && err != nil {
		return nil, false, fmt.Errorf("settings hooks: %w", err)
	}
	entries, err := parseArray(hooks.get("PreToolUse"))
	if err != nil {
		return nil, false, fmt.Errorf("settings hooks.PreToolUse: %w", err)
	}

	entries, changed, err = setHookCommand(entries, command)
	if err != nil {
		return nil, false, err
	}
	if !changed {
		return settings, false, nil
	}

	pre, err := json.Marshal(entries)
	if err != nil {
		return nil, false, err
	}
	hooks.set("PreToolUse", pre)
	hooksJSON, err := hooks.marshal()
	if err != nil {
		return nil, false, err
	}
	root.set("hooks", hooksJSON)
	rootJSON, err := root.marshal()
	if err != nil {
		return nil, false, err
	}
	var out bytes.Buffer
	if err := json.Indent(&out, rootJSON, "", "  "); err != nil {
		return nil, false, err
	}
	out.WriteByte('\n')
	return out.Bytes(), true, nil
}

type hookEntry struct {
	Matcher string        `json:"matcher"`
	Hooks   []hookHandler `json:"hooks"`
}

type hookHandler struct {
	Type    string `json:"type"`
	Command string `json:"command"`
}

// setHookCommand updates the dbguardian hook among the Bash entries, or adds
// an entry for it.
func setHookCommand(entries []json.RawMessage, command string) ([]json.RawMessage, bool, error) {
	for i, raw := range entries {
		entry, err := parseObject(raw)
		if err != nil {
			return nil, false, fmt.Errorf("settings hooks.PreToolUse entry: %w", err)
		}
		if entry.stringValue("matcher") != "Bash" {
			continue
		}
		hooks, err := parseArray(entry.get("hooks"))
		if err != nil {
			return nil, false, fmt.Errorf("settings hooks.PreToolUse entry hooks: %w", err)
		}
		for j, hookRaw := range hooks {
			hook, err := parseObject(hookRaw)
			if err != nil {
				return nil, false, fmt.Errorf("settings hook: %w", err)
			}
			current := hook.stringValue("command")
			if !hookCommandPattern.MatchString(current) {
				continue
			}
			if current == command {
				return entries, false, nil
			}
			value, _ := json.Marshal(command)
			hook.set("command", value)
			if hooks[j], err = hook.marshal(); err != nil {
				return nil, false, err
			}
			hooksJSON, err := json.Marshal(hooks)
			if err != nil {
				return nil, false, err
			}
			entry.set("hooks", hooksJSON)
			if entries[i], err = entry.marshal(); err != nil {
				return nil, false, err
			}
			return entries, true, nil
		}
	}
	entry, err := json.Marshal(hookEntry{
		Matcher: "Bash",
		Hooks:   []hookHandler{{Type: "command", Command: command}},
	})
	if err != nil {
		return nil, false, err
	}
	return append(entries, entry), true, nil
}

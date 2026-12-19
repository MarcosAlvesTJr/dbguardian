package claudesettings

import (
	"encoding/json"
	"strings"
	"testing"
)

const command = "/usr/local/bin/dbguardian hook"

type settings struct {
	Hooks map[string][]struct {
		Matcher string `json:"matcher"`
		Hooks   []struct {
			Type    string `json:"type"`
			Command string `json:"command"`
		} `json:"hooks"`
	} `json:"hooks"`
}

func decode(t *testing.T, data []byte) settings {
	t.Helper()
	var s settings
	if err := json.Unmarshal(data, &s); err != nil {
		t.Fatalf("result is not valid settings JSON: %v\n%s", err, data)
	}
	return s
}

func bashCommands(s settings) []string {
	var out []string
	for _, entry := range s.Hooks["PreToolUse"] {
		if entry.Matcher != "Bash" {
			continue
		}
		for _, h := range entry.Hooks {
			out = append(out, h.Command)
		}
	}
	return out
}

func TestAddHookToEmptySettings(t *testing.T) {
	for _, input := range []string{"", "{}", "  \n"} {
		out, changed, err := AddHook([]byte(input), command)
		if err != nil || !changed {
			t.Fatalf("AddHook(%q) = changed %v, %v", input, changed, err)
		}
		if got := bashCommands(decode(t, out)); len(got) != 1 || got[0] != command {
			t.Errorf("AddHook(%q) Bash hooks = %v", input, got)
		}
	}
}

func TestAddHookKeepsOtherSettings(t *testing.T) {
	input := `{
  "model": "opus",
  "permissions": {"allow": ["Bash(ls:*)"]},
  "hooks": {
    "PreToolUse": [
      {"matcher": "Bash", "hooks": [{"type": "command", "command": "rtk hook claude"}]},
      {"matcher": "Edit", "hooks": [{"type": "command", "command": "lint"}]}
    ],
    "Stop": [{"hooks": [{"type": "command", "command": "notify"}]}]
  },
  "zzz": 1
}`
	out, changed, err := AddHook([]byte(input), command)
	if err != nil || !changed {
		t.Fatalf("AddHook = changed %v, %v", changed, err)
	}
	text := string(out)
	for _, want := range []string{`"model": "opus"`, `"Bash(ls:*)"`, `"rtk hook claude"`, `"lint"`, `"notify"`, `"zzz": 1`} {
		if !strings.Contains(text, want) {
			t.Errorf("result lost %s:\n%s", want, text)
		}
	}
	if strings.Index(text, `"model"`) > strings.Index(text, `"zzz"`) {
		t.Errorf("result reordered the keys:\n%s", text)
	}
	if got := bashCommands(decode(t, out)); len(got) != 2 || got[1] != command {
		t.Errorf("Bash hooks = %v, want rtk then dbguardian", got)
	}
}

func TestAddHookTwiceChangesNothing(t *testing.T) {
	first, _, err := AddHook(nil, command)
	if err != nil {
		t.Fatal(err)
	}
	second, changed, err := AddHook(first, command)
	if err != nil || changed || string(second) != string(first) {
		t.Errorf("second AddHook = changed %v, %v; want the same file", changed, err)
	}
}

func TestAddHookUpdatesTheBinaryPath(t *testing.T) {
	cases := []string{"/old/bin/dbguardian hook", "dbguardian hook", "'/path with space/dbguardian' hook"}
	for _, old := range cases {
		input, _, err := AddHook(nil, old)
		if err != nil {
			t.Fatal(err)
		}
		out, changed, err := AddHook(input, command)
		if err != nil || !changed {
			t.Fatalf("AddHook over %q = changed %v, %v", old, changed, err)
		}
		if got := bashCommands(decode(t, out)); len(got) != 1 || got[0] != command {
			t.Errorf("Bash hooks after replacing %q = %v", old, got)
		}
	}
}

func TestAddHookRejectsInvalidSettings(t *testing.T) {
	cases := map[string]string{
		"not JSON":             `{"model": `,
		"array":                `[]`,
		"trailing data":        `{} {}`,
		"hooks not an object":  `{"hooks": []}`,
		"PreToolUse not array": `{"hooks": {"PreToolUse": {}}}`,
		"entry not an object":  `{"hooks": {"PreToolUse": [1]}}`,
	}
	for name, input := range cases {
		if _, _, err := AddHook([]byte(input), command); err == nil {
			t.Errorf("%s: AddHook(%q) succeeded, want an error", name, input)
		}
	}
}

func TestAddHookWritesTypeBeforeCommand(t *testing.T) {
	out, _, err := AddHook(nil, command)
	if err != nil {
		t.Fatal(err)
	}
	text := string(out)
	if strings.Index(text, `"type"`) > strings.Index(text, `"command"`) {
		t.Errorf("the hook lists command before type:\n%s", text)
	}
}

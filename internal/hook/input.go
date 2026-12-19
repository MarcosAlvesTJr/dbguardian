package hook

import (
	"encoding/json"
	"errors"
)

// input is the part of Claude Code's PreToolUse input the rules read.
type input struct {
	Cwd       string `json:"cwd"`
	ToolName  string `json:"tool_name"`
	ToolInput *struct {
		Command *string `json:"command"`
	} `json:"tool_input"`
}

func parseInput(data []byte) (*input, error) {
	var in *input
	if err := json.Unmarshal(data, &in); err != nil {
		return nil, err
	}
	if in == nil {
		return nil, errors.New("not a JSON object")
	}
	return in, nil
}

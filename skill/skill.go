// Package skill holds the Claude Code skill that teaches Claude to use
// dbguardian, embedded so that an installed binary can write it.
package skill

import _ "embed"

// Markdown is the content of SKILL.md.
//
//go:embed SKILL.md
var Markdown []byte

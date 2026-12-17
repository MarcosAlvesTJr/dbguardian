package shell

import (
	"slices"
	"strings"
)

type optionSet struct {
	shortValue string
	shortFlag  string
	longValue  []string
	longFlag   []string
	// numeric also accepts -N, which nice uses as an adjustment.
	numeric bool
}

var (
	dockerExecOptions = optionSet{
		shortValue: "euw",
		shortFlag:  "itd",
		longValue:  []string{"env", "user", "workdir", "env-file", "detach-keys"},
		longFlag:   []string{"privileged", "interactive", "tty", "detach"},
	}
	composeExecOptions = optionSet{
		shortValue: "euw",
		shortFlag:  "Tdit",
		longValue:  []string{"env", "user", "workdir", "index"},
		longFlag:   []string{"no-TTY", "detach", "privileged"},
	}
	envOptions = optionSet{
		shortValue: "u",
		shortFlag:  "i",
		longValue:  []string{"unset"},
		longFlag:   []string{"ignore-environment"},
	}
	sudoOptions = optionSet{
		shortValue: "ugpCDrtU",
		shortFlag:  "EHnSbiskKAP",
		longValue:  []string{"user", "group", "prompt", "close-from", "chdir", "role", "type", "other-user"},
		longFlag:   []string{"preserve-env", "set-home", "login", "shell", "non-interactive", "stdin", "background", "preserve-groups", "reset-timestamp"},
	}
	timeoutOptions = optionSet{
		shortValue: "ks",
		shortFlag:  "v",
		longValue:  []string{"kill-after", "signal"},
		longFlag:   []string{"verbose", "preserve-status", "foreground"},
	}
	timeOptions = optionSet{
		shortValue: "fo",
		shortFlag:  "pvaq",
		longValue:  []string{"format", "output"},
		longFlag:   []string{"portability", "verbose", "append", "quiet"},
	}
	niceOptions = optionSet{
		shortValue: "n",
		longValue:  []string{"adjustment"},
		numeric:    true,
	}
	commandOptions = optionSet{shortFlag: "pvV"}
	execOptions    = optionSet{shortValue: "a", shortFlag: "cl"}
)

// skipOptions returns the index of the first word after the options in words.
// It returns false when an option is not in opts or a word is not literal, so
// the command cannot be followed.
func skipOptions(words []Word, opts optionSet) (int, bool) {
	i := 0
	for i < len(words) {
		word := words[i]
		if !word.Literal {
			return 0, false
		}
		v := word.Value
		switch {
		case v == "--":
			return min(i+1, len(words)), true
		case v == "-" || !strings.HasPrefix(v, "-"):
			return i, true
		case strings.HasPrefix(v, "--"):
			name, _, inline := strings.Cut(v[2:], "=")
			switch {
			case slices.Contains(opts.longValue, name):
				if inline {
					i++
				} else {
					i += 2
				}
			case slices.Contains(opts.longFlag, name):
				i++
			default:
				return 0, false
			}
		case opts.numeric && isNumber(v[1:]):
			i++
		default:
			consumed, ok := shortCluster(v[1:], opts)
			if !ok {
				return 0, false
			}
			i += consumed
		}
	}
	return min(i, len(words)), true
}

// shortCluster returns how many words a cluster of short options uses: the
// option that takes a value uses the rest of the cluster, or the next word.
func shortCluster(letters string, opts optionSet) (int, bool) {
	for j := range len(letters) {
		letter := letters[j : j+1]
		switch {
		case strings.Contains(opts.shortValue, letter):
			if j+1 < len(letters) {
				return 1, true
			}
			return 2, true
		case strings.Contains(opts.shortFlag, letter):
		default:
			return 0, false
		}
	}
	return 1, true
}

func isNumber(s string) bool {
	if s == "" {
		return false
	}
	for _, c := range s {
		if c < '0' || c > '9' {
			return false
		}
	}
	return true
}

func isAssignment(word string) bool {
	name, _, ok := strings.Cut(word, "=")
	if !ok || name == "" {
		return false
	}
	for i, c := range name {
		isLetter := c == '_' || (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z')
		if !isLetter && (i == 0 || c < '0' || c > '9') {
			return false
		}
	}
	return true
}

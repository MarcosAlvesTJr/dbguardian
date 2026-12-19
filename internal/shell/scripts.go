package shell

import "strings"

// shell handles sh, bash and zsh. A script given with -c or read from a heredoc
// or here-string is followed; a script file is not read.
func (w *walker) shell(args []Word, c ctx) error {
	for i := 0; i < len(args); i++ {
		a := args[i]
		if !a.Literal {
			return w.opaque(a.Raw, "the shell arguments are not literal")
		}
		if a.Value == "-" || (a.Value == "--" && i+1 == len(args)) {
			break
		}
		if a.Value == "--" || !strings.HasPrefix(a.Value, "-") {
			return nil
		}
		if strings.HasPrefix(a.Value, "--") {
			continue
		}
		letters := a.Value[1:]
		if strings.Contains(letters, "c") {
			if i+1 >= len(args) {
				return nil
			}
			script := args[i+1]
			if !script.Literal {
				return w.opaque(script.Raw, "the script is not literal")
			}
			return w.parseAndWalk(script.Value, c)
		}
		if strings.Contains(letters, "o") {
			i++
		}
	}
	return w.stdinShellScript(c)
}

func (w *walker) stdinShellScript(c ctx) error {
	switch c.stdin.Kind {
	case StdinHeredoc, StdinHereString:
		if !c.stdin.Word.Literal {
			return w.opaque(c.stdin.Word.Raw, "the shell script is not literal")
		}
		return w.parseAndWalk(c.stdin.Word.Value, ctx{container: c.container, stdin: Stdin{Kind: StdinShellScript}})
	case StdinPipe:
		return w.opaque(w.src, "the shell script comes from a pipe")
	case StdinFile:
		return w.opaque(w.src, "the shell script comes from a file")
	}
	return nil
}

func (w *walker) eval(args []Word, c ctx) error {
	values := make([]string, 0, len(args))
	for _, a := range args {
		if !a.Literal {
			return w.opaque(a.Raw, "the eval argument is not literal")
		}
		values = append(values, a.Value)
	}
	if len(values) == 0 {
		return nil
	}
	return w.parseAndWalk(strings.Join(values, " "), c)
}

func (w *walker) parseAndWalk(script string, c ctx) error {
	file, err := parse(script)
	if err != nil {
		return w.opaque(script, "the script cannot be parsed")
	}
	sub := &walker{src: script, program: w.program, pattern: w.pattern, out: w.out}
	return sub.stmts(file.Stmts, c)
}

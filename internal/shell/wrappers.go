package shell

import "strings"

func (w *walker) docker(name string, args []Word, c ctx) error {
	if len(args) == 0 || !args[0].Literal {
		return w.opaque(w.src, "the docker subcommand is not literal")
	}
	switch {
	case args[0].Value == "exec":
		return w.containerExec(args[1:], dockerExecOptions, c)
	case name == "docker" && args[0].Value == "compose":
		if len(args) < 2 || !args[1].Literal {
			return w.opaque(w.src, "the docker compose subcommand is not literal")
		}
		if args[1].Value == "exec" {
			return w.containerExec(args[2:], composeExecOptions, c)
		}
	}
	return w.unknown(name, args)
}

func (w *walker) compose(args []Word, c ctx) error {
	if len(args) == 0 || !args[0].Literal {
		return w.opaque(w.src, "the docker-compose subcommand is not literal")
	}
	if args[0].Value == "exec" {
		return w.containerExec(args[1:], composeExecOptions, c)
	}
	return w.unknown("docker-compose", args)
}

// containerExec handles docker exec and docker compose exec: the next word after
// the options is the container or service, and the rest is the command.
func (w *walker) containerExec(args []Word, opts optionSet, c ctx) error {
	i, ok := skipOptions(args, opts)
	if !ok {
		return w.opaque(w.src, "an option of docker exec is not known")
	}
	if i >= len(args) {
		return nil
	}
	c.container = true
	return w.run(args[i+1:], c)
}

func (w *walker) wrapper(args []Word, opts optionSet, c ctx) error {
	i, ok := skipOptions(args, opts)
	if !ok {
		return w.opaque(w.src, "an option of the wrapper command is not known")
	}
	return w.run(args[i:], c)
}

func (w *walker) env(args []Word, c ctx) error {
	i, ok := skipOptions(args, envOptions)
	if !ok {
		return w.opaque(w.src, "an option of env is not known")
	}
	for i < len(args) && args[i].Literal && isAssignment(args[i].Value) {
		i++
	}
	return w.run(args[i:], c)
}

// timeout takes a DURATION argument after its options.
func (w *walker) timeout(args []Word, c ctx) error {
	i, ok := skipOptions(args, timeoutOptions)
	if !ok {
		return w.opaque(w.src, "an option of timeout is not known")
	}
	return w.run(after(args, i+1), c)
}

// With -v or -V, command only looks a command up and runs nothing.
func (w *walker) commandBuiltin(args []Word, c ctx) error {
	i, ok := skipOptions(args, commandOptions)
	if !ok {
		return w.opaque(w.src, "an option of command is not known")
	}
	for _, a := range args[:i] {
		if strings.HasPrefix(a.Value, "-") && strings.ContainsAny(a.Value, "vV") {
			return nil
		}
	}
	return w.run(args[i:], c)
}

func after(words []Word, i int) []Word {
	if i > len(words) {
		return nil
	}
	return words[i:]
}

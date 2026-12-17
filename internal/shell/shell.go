// Package shell finds the psql calls in a Bash command line, looking through
// wrapper commands such as docker exec, sudo and sh -c.
package shell

import (
	"errors"
	"fmt"
	"path"
	"regexp"
	"strings"

	"mvdan.cc/sh/v3/syntax"
)

// Invocation is one psql call found in a command line.
type Invocation struct {
	// Args are the arguments after the psql command name.
	Args []Word
	// Container is true when psql runs inside a container (docker exec and similar).
	Container bool
	// Stdin is where psql reads its standard input.
	Stdin Stdin
}

// StdinKind says how a process gets its standard input.
type StdinKind int

const (
	// StdinNone means no redirect or pipe: the input is whatever the shell has.
	StdinNone StdinKind = iota
	// StdinPipe means the input comes from the previous command in a pipeline.
	StdinPipe
	// StdinHeredoc means a heredoc (<<, <<-); Word is the body.
	StdinHeredoc
	// StdinHereString means a here-string (<<<); Word is the value.
	StdinHereString
	// StdinFile means a file redirect (<); Word is the path on the host.
	StdinFile
	// StdinUnsupported means a redirect this package does not interpret.
	StdinUnsupported
	// StdinShellScript means the command runs inside a script that a shell reads
	// from its stdin, so the command would read the rest of that script.
	StdinShellScript
)

// Stdin is the standard input source of a command.
type Stdin struct {
	Kind StdinKind
	Word Word
}

// ctx is what a command inherits from the commands and redirects around it.
type ctx struct {
	container bool
	stdin     Stdin
}

// Find returns the psql calls in command. A non-nil error means the command must
// be denied, because psql is run in a way this package cannot check.
func Find(command string) ([]Invocation, error) {
	file, err := parse(command)
	if err != nil {
		if strings.Contains(command, "psql") {
			return nil, errors.New("cannot parse the command, so the psql call cannot be checked")
		}
		return nil, nil
	}
	var found []Invocation
	w := &walker{src: command, out: &found}
	if err := w.stmts(file.Stmts, ctx{}); err != nil {
		return nil, err
	}
	return found, nil
}

func parse(src string) (*syntax.File, error) {
	return syntax.NewParser(syntax.Variant(syntax.LangBash)).Parse(strings.NewReader(src), "")
}

// src is the parsed text: node offsets index into it.
type walker struct {
	src string
	out *[]Invocation
}

func (w *walker) raw(n syntax.Node) string {
	return w.src[n.Pos().Offset():n.End().Offset()]
}

// opaque is the outcome when a command cannot be followed: it is denied only if
// the text it was found in mentions psql.
func opaque(text, reason string) error {
	if strings.Contains(text, "psql") {
		return fmt.Errorf("cannot check the psql call because %s", reason)
	}
	return nil
}

func (w *walker) stmts(list []*syntax.Stmt, c ctx) error {
	for _, s := range list {
		if err := w.stmt(s, c); err != nil {
			return err
		}
	}
	return nil
}

func (w *walker) stmt(s *syntax.Stmt, c ctx) error {
	for _, r := range s.Redirs {
		if stdin, ok := w.stdinRedirect(r); ok {
			c.stdin = stdin
		}
		if err := w.nested(r, c); err != nil {
			return err
		}
	}
	if s.Cmd == nil {
		return nil
	}
	return w.command(s.Cmd, c)
}

func (w *walker) command(cmd syntax.Command, c ctx) error {
	switch x := cmd.(type) {
	case *syntax.CallExpr:
		return w.call(x, c)
	case *syntax.BinaryCmd:
		if err := w.stmt(x.X, c); err != nil {
			return err
		}
		if x.Op == syntax.Pipe || x.Op == syntax.PipeAll {
			c.stdin = Stdin{Kind: StdinPipe}
		}
		return w.stmt(x.Y, c)
	default:
		// Compound commands (blocks, loops, if, case, functions) pass their
		// context to the statements inside them.
		return w.nested(cmd, c)
	}
}

// nested walks every statement and substitution under node. Statements keep
// the context c; substitutions start a new one, because their output, not the
// outer stdin, is what they produce.
func (w *walker) nested(node syntax.Node, c ctx) error {
	var err error
	syntax.Walk(node, func(n syntax.Node) bool {
		if err != nil {
			return false
		}
		switch n := n.(type) {
		case *syntax.Stmt:
			err = w.stmt(n, c)
			return false
		case *syntax.CmdSubst:
			err = w.stmts(n.Stmts, ctx{})
			return false
		case *syntax.ProcSubst:
			err = w.stmts(n.Stmts, ctx{})
			return false
		}
		return true
	})
	return err
}

func (w *walker) call(x *syntax.CallExpr, c ctx) error {
	for _, a := range x.Assigns {
		if err := w.nested(a, c); err != nil {
			return err
		}
	}
	words := make([]Word, 0, len(x.Args))
	for _, a := range x.Args {
		if err := w.nested(a, c); err != nil {
			return err
		}
		words = append(words, w.word(a))
	}
	return w.run(words, c)
}

func (w *walker) run(words []Word, c ctx) error {
	if len(words) == 0 {
		return nil
	}
	if !words[0].Literal {
		return opaque(w.src, "the command name is not literal")
	}
	name := path.Base(words[0].Value)
	args := words[1:]
	switch name {
	case "psql":
		*w.out = append(*w.out, Invocation{Args: args, Container: c.container, Stdin: c.stdin})
		return nil
	case "docker", "podman":
		return w.docker(name, args, c)
	case "docker-compose":
		return w.compose(args, c)
	case "env":
		return w.env(args, c)
	case "sudo":
		return w.wrapper(args, sudoOptions, c)
	case "timeout":
		return w.timeout(args, c)
	case "time":
		return w.wrapper(args, timeOptions, c)
	case "nice":
		return w.wrapper(args, niceOptions, c)
	case "command":
		return w.commandBuiltin(args, c)
	case "exec":
		return w.wrapper(args, execOptions, c)
	case "rtk":
		return w.run(args, c)
	case "sh", "bash", "zsh":
		return w.shell(args, c)
	case "eval":
		return w.eval(args, c)
	case "xargs":
		for _, a := range args {
			if strings.Contains(a.Raw, "psql") {
				return errors.New("psql in xargs is not allowed because xargs supplies its arguments on stdin")
			}
		}
		return nil
	}
	return unknown(name, args)
}

// Commands that never run their arguments as a command, so a psql argument is only text.
var nonExecuting = map[string]bool{
	"echo": true, "printf": true, "git": true, "gh": true, "grep": true, "egrep": true, "fgrep": true,
	"rg": true, "man": true, "which": true, "whereis": true, "type": true,
	"cat": true, "less": true, "head": true, "tail": true, "ls": true, "wc": true,
	"cd": true, "pushd": true, "mkdir": true, "touch": true, "cp": true, "mv": true, "rm": true,
	"go": true, "open": true, "code": true, "zed": true,
}

// psqlCommand matches psql where it would run as a command: the bare name or an
// absolute path, alone or at the start of a command inside a string. A relative
// path such as ./internal/psql is a file, not the client.
var psqlCommand = regexp.MustCompile("(^|[\\s;&|()`'\"])(/[^\\s;&|()`'\"]*/)?psql($|[\\s;&|)`'\"])")

// unknown denies a command this package does not follow when an argument
// mentions psql, because a wrapper list can never include every command that
// runs another one (nohup, find -exec, ssh, kubectl exec, ...).
func unknown(name string, args []Word) error {
	if nonExecuting[name] {
		return nil
	}
	for _, a := range args {
		if psqlCommand.MatchString(a.Raw) {
			return fmt.Errorf("psql passed to %s cannot be checked; run psql directly", name)
		}
	}
	return nil
}

func (w *walker) docker(name string, args []Word, c ctx) error {
	if len(args) == 0 || !args[0].Literal {
		return opaque(w.src, "the docker subcommand is not literal")
	}
	switch {
	case args[0].Value == "exec":
		return w.containerExec(args[1:], dockerExecOptions, c)
	case name == "docker" && args[0].Value == "compose":
		if len(args) < 2 || !args[1].Literal {
			return opaque(w.src, "the docker compose subcommand is not literal")
		}
		if args[1].Value == "exec" {
			return w.containerExec(args[2:], composeExecOptions, c)
		}
	}
	return unknown(name, args)
}

func (w *walker) compose(args []Word, c ctx) error {
	if len(args) == 0 || !args[0].Literal {
		return opaque(w.src, "the docker-compose subcommand is not literal")
	}
	if args[0].Value == "exec" {
		return w.containerExec(args[1:], composeExecOptions, c)
	}
	return unknown("docker-compose", args)
}

// containerExec handles docker exec and docker compose exec: the next word after
// the options is the container or service, and the rest is the command.
func (w *walker) containerExec(args []Word, opts optionSet, c ctx) error {
	i, ok := skipOptions(args, opts)
	if !ok {
		return opaque(w.src, "an option of docker exec is not known")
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
		return opaque(w.src, "an option of the wrapper command is not known")
	}
	return w.run(args[i:], c)
}

func (w *walker) env(args []Word, c ctx) error {
	i, ok := skipOptions(args, envOptions)
	if !ok {
		return opaque(w.src, "an option of env is not known")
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
		return opaque(w.src, "an option of timeout is not known")
	}
	return w.run(after(args, i+1), c)
}

// With -v or -V, command only looks a command up and runs nothing.
func (w *walker) commandBuiltin(args []Word, c ctx) error {
	i, ok := skipOptions(args, commandOptions)
	if !ok {
		return opaque(w.src, "an option of command is not known")
	}
	for _, a := range args[:i] {
		if strings.HasPrefix(a.Value, "-") && strings.ContainsAny(a.Value, "vV") {
			return nil
		}
	}
	return w.run(args[i:], c)
}

// shell handles sh, bash and zsh. A script given with -c or read from a heredoc
// or here-string is followed; a script file is not read.
func (w *walker) shell(args []Word, c ctx) error {
	for i := 0; i < len(args); i++ {
		a := args[i]
		if !a.Literal {
			return opaque(a.Raw, "the shell arguments are not literal")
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
				return opaque(script.Raw, "the script is not literal")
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
			return opaque(c.stdin.Word.Raw, "the shell script is not literal")
		}
		return w.parseAndWalk(c.stdin.Word.Value, ctx{container: c.container, stdin: Stdin{Kind: StdinShellScript}})
	case StdinPipe:
		return opaque(w.src, "the shell script comes from a pipe")
	case StdinFile:
		return opaque(w.src, "the shell script comes from a file")
	}
	return nil
}

func (w *walker) eval(args []Word, c ctx) error {
	values := make([]string, 0, len(args))
	for _, a := range args {
		if !a.Literal {
			return opaque(a.Raw, "the eval argument is not literal")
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
		return opaque(script, "the script cannot be parsed")
	}
	sub := &walker{src: script, out: w.out}
	return sub.stmts(file.Stmts, c)
}

func (w *walker) stdinRedirect(r *syntax.Redirect) (Stdin, bool) {
	if r.N != nil && r.N.Value != "0" {
		return Stdin{}, false
	}
	switch r.Op {
	case syntax.Hdoc, syntax.DashHdoc:
		body := w.heredocBody(r.Word, r.Hdoc)
		if r.Op == syntax.DashHdoc {
			body.Value = stripLeadingTabs(body.Value)
		}
		return Stdin{Kind: StdinHeredoc, Word: body}, true
	case syntax.WordHdoc:
		return Stdin{Kind: StdinHereString, Word: w.word(r.Word)}, true
	case syntax.RdrIn:
		return Stdin{Kind: StdinFile, Word: w.word(r.Word)}, true
	case syntax.RdrInOut, syntax.DplIn:
		return Stdin{Kind: StdinUnsupported}, true
	}
	return Stdin{}, false
}

// stripLeadingTabs removes the tabs that <<- removes from each line of a heredoc.
func stripLeadingTabs(body string) string {
	lines := strings.Split(body, "\n")
	for i, line := range lines {
		lines[i] = strings.TrimLeft(line, "\t")
	}
	return strings.Join(lines, "\n")
}

func after(words []Word, i int) []Word {
	if i > len(words) {
		return nil
	}
	return words[i:]
}

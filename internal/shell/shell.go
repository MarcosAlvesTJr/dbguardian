// Package shell finds the calls of a program, such as psql, in a Bash command
// line, looking through wrapper commands such as docker exec, sudo and sh -c.
package shell

import (
	"errors"
	"fmt"
	"path"
	"regexp"
	"strings"

	"mvdan.cc/sh/v3/syntax"
)

// ErrUnresolvedExecution means a shell expansion can choose a command or script at runtime.
var ErrUnresolvedExecution = errors.New("cannot resolve shell execution")

// Invocation is one call of the program found in a command line.
type Invocation struct {
	// Args are the arguments after the program name.
	Args []Word
	// Container is true when the program runs inside a container (docker exec and similar).
	Container bool
	// Stdin is where the program reads its standard input.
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

type ctx struct {
	container bool
	stdin     Stdin
}

// Find returns the calls of program in command. A non-nil error means program
// may run in a way this package cannot follow.
func Find(command, program string) ([]Invocation, error) {
	file, err := parse(command)
	if err != nil {
		if strings.Contains(command, program) {
			return nil, fmt.Errorf("cannot parse the command, so the %s call cannot be checked", program)
		}
		return nil, nil
	}
	var found []Invocation
	w := &walker{src: command, program: program, pattern: commandPattern(program), out: &found}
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
	src     string
	program string
	pattern *regexp.Regexp
	out     *[]Invocation
}

func (w *walker) raw(n syntax.Node) string {
	return w.src[n.Pos().Offset():n.End().Offset()]
}

// opaque is the outcome when a command cannot be followed: it is an error only
// if the text it was found in mentions the program.
func (w *walker) opaque(text, reason string) error {
	if strings.Contains(text, w.program) {
		return fmt.Errorf("cannot check the %s call because %s", w.program, reason)
	}
	return nil
}

func (w *walker) unresolved(reason string) error {
	return fmt.Errorf("%w: %s", ErrUnresolvedExecution, reason)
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
		return w.unresolved("the command name is not literal")
	}
	name := path.Base(words[0].Value)
	args := words[1:]
	if name == w.program {
		*w.out = append(*w.out, Invocation{Args: args, Container: c.container, Stdin: c.stdin})
		return nil
	}
	switch name {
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
			if strings.Contains(a.Raw, w.program) {
				return fmt.Errorf("%s in xargs cannot be checked because xargs supplies its arguments on stdin", w.program)
			}
		}
		return nil
	}
	return w.unknown(name, args)
}

var nonExecuting = map[string]bool{
	"echo": true, "printf": true, "git": true, "gh": true, "grep": true, "egrep": true, "fgrep": true,
	"rg": true, "man": true, "which": true, "whereis": true, "type": true,
	"cat": true, "less": true, "head": true, "tail": true, "ls": true, "wc": true,
	"cd": true, "pushd": true, "mkdir": true, "touch": true, "cp": true, "mv": true, "rm": true,
	"go": true, "open": true, "code": true, "zed": true,
}

// commandPattern matches program where it would run as a command: the bare name
// or an absolute path, alone or at the start of a command inside a string. A
// relative path such as ./internal/psql is a file, not the program.
func commandPattern(program string) *regexp.Regexp {
	return regexp.MustCompile("(^|[\\s;&|()`'\"])(/[^\\s;&|()`'\"]*/)?" + regexp.QuoteMeta(program) + "($|[\\s;&|)`'\"])")
}

// unknown is an error for a command this package does not follow when an
// argument mentions the program, because a wrapper list can never include every
// command that runs another one (nohup, find -exec, ssh, kubectl exec, ...).
func (w *walker) unknown(name string, args []Word) error {
	if nonExecuting[name] {
		return nil
	}
	for _, a := range args {
		if w.pattern.MatchString(a.Raw) {
			return fmt.Errorf("%s passed to %s cannot be checked; run %s directly", w.program, name, w.program)
		}
	}
	return nil
}

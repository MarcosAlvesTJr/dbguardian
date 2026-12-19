package connectioncmd

import (
	"errors"
	"fmt"
	"os"

	"golang.org/x/term"

	"github.com/MarcosAlvesTJr/dbguardian/internal/connection"
)

// readPasswordFromTerminal reads from the terminal device instead of stdin, so
// a program without a terminal, such as Claude, cannot supply the password.
func readPasswordFromTerminal(prompt string) (string, error) {
	tty, err := os.OpenFile("/dev/tty", os.O_RDWR, 0)
	if err != nil {
		return "", errors.New("no terminal to ask for the password: run this command yourself in a terminal")
	}
	defer tty.Close()
	fmt.Fprint(tty, prompt)
	password, err := term.ReadPassword(int(tty.Fd()))
	fmt.Fprintln(tty)
	if err != nil {
		return "", fmt.Errorf("cannot read the password: %w", err)
	}
	if len(password) == 0 {
		return "", errors.New("the password is empty")
	}
	return string(password), nil
}

func passwordPrompt(label string, s connection.Settings) string {
	return fmt.Sprintf("%s for %s@%s:%d/%s: ", label, s.User, s.Host, s.Port, s.Database)
}

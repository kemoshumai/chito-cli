package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/zalando/go-keyring"
	"golang.org/x/term"
)

type connection struct {
	URL   string
	Token string
}

func execute(args []string) error {
	if len(args) == 1 && args[0] == "logout" {
		return keyring.Delete("chito-cli", "default")
	}
	if len(args) == 2 && args[0] == "login" && args[1] != "--help" {
		if isShareURL(args[1]) {
			c := connection{URL: args[1]}
			if err := run([]string{"list", "--limit", "1"}, c.URL, "", os.Stdin, io.Discard); err != nil {
				return err
			}
			data, err := json.Marshal(c)
			if err != nil {
				return err
			}
			return keyring.Set("chito-cli", "default", string(data))
		}
		if !term.IsTerminal(int(os.Stdin.Fd())) {
			return errors.New("use CHITO_URL and CHITO_API_KEY for non-interactive authentication")
		}
		fmt.Fprint(os.Stderr, "API token: ")
		secret, err := term.ReadPassword(int(os.Stdin.Fd()))
		fmt.Fprintln(os.Stderr)
		if err != nil {
			return err
		}
		c := connection{args[1], strings.TrimSpace(string(secret))}
		if err = run([]string{"whoami"}, c.URL, c.Token, os.Stdin, io.Discard); err != nil {
			return err
		}
		data, err := json.Marshal(c)
		if err != nil {
			return err
		}
		return keyring.Set("chito-cli", "default", string(data))
	}
	if len(args) > 0 && args[0] == "--share" {
		return run(args, "", "", os.Stdin, os.Stdout)
	}
	base, key := os.Getenv("CHITO_URL"), os.Getenv("CHITO_API_KEY")
	// Never reuse a stored token with an environment-supplied URL.
	if base == "" && key == "" && len(args) > 0 && args[len(args)-1] != "--help" && args[0] != "help" {
		if value, err := keyring.Get("chito-cli", "default"); err == nil {
			var c connection
			if err = json.Unmarshal([]byte(value), &c); err != nil {
				return err
			}
			base, key = c.URL, c.Token
		}
	}
	return run(args, base, key, os.Stdin, os.Stdout)
}

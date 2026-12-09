package main

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/jsxcultivator/ferry/internal/auth"
	"github.com/jsxcultivator/ferry/internal/config"
	"github.com/jsxcultivator/ferry/internal/store"
	"golang.org/x/term"
)

func openDBForCLI(args []string) (*store.DB, []string, error) {
	configFile, rest := parseFlagConfig(args)
	cfg, err := config.Load(configFile)
	if err != nil {
		return nil, nil, fmt.Errorf("loading config: %w", err)
	}
	if err := os.MkdirAll(cfg.DataDir, 0700); err != nil {
		return nil, nil, fmt.Errorf("creating data dir: %w", err)
	}
	db, err := store.Open(filepath.Join(cfg.DataDir, "ferry.db"))
	if err != nil {
		return nil, nil, fmt.Errorf("opening database: %w", err)
	}
	return db, rest, nil
}

// openDBForCLIConfig is like openDBForCLI but takes an already-extracted
// --config value directly (used by subcommands that parse their own flags
// with parseUserFlags, which strips --config before this is called).
func openDBForCLIConfig(configFile string) (*store.DB, error) {
	cfg, err := config.Load(configFile)
	if err != nil {
		return nil, fmt.Errorf("loading config: %w", err)
	}
	if err := os.MkdirAll(cfg.DataDir, 0700); err != nil {
		return nil, fmt.Errorf("creating data dir: %w", err)
	}
	db, err := store.Open(filepath.Join(cfg.DataDir, "ferry.db"))
	if err != nil {
		return nil, fmt.Errorf("opening database: %w", err)
	}
	return db, nil
}

func cmdUser(args []string) error {
	if len(args) == 0 {
		return fmt.Errorf("usage: ferry user <add|passwd|list|del|reset-totp>")
	}
	sub := args[0]
	rest := args[1:]
	switch sub {
	case "add":
		return userAdd(rest)
	case "passwd":
		return userPasswd(rest)
	case "list":
		return userList(rest)
	case "del":
		return userDel(rest)
	case "reset-totp":
		return userResetTOTP(rest)
	default:
		return fmt.Errorf("unknown user subcommand %q", sub)
	}
}

type flagSet struct {
	admin         bool
	root          string
	noTerminal    bool
	readOnly      bool
	passwordStdin bool
	config        string
	positional    []string
}

// parseUserFlags parses every flag any `ferry user ...` subcommand accepts,
// in any order relative to the positional username argument (before, after,
// or interleaved), including --config (shared with serve/backup per
// CONFIGURATION.md).
func parseUserFlags(args []string) flagSet {
	var fs flagSet
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--admin":
			fs.admin = true
		case "--root":
			if i+1 < len(args) {
				fs.root = args[i+1]
				i++
			}
		case "--no-terminal":
			fs.noTerminal = true
		case "--read-only":
			fs.readOnly = true
		case "--password-stdin":
			fs.passwordStdin = true
		case "--config":
			if i+1 < len(args) {
				fs.config = args[i+1]
				i++
			}
		default:
			fs.positional = append(fs.positional, args[i])
		}
	}
	return fs
}

func readPassword(stdin bool) (string, error) {
	if stdin {
		sc := bufio.NewScanner(os.Stdin)
		if !sc.Scan() {
			return "", fmt.Errorf("no password on stdin")
		}
		return sc.Text(), nil
	}
	fmt.Fprint(os.Stderr, "Password: ")
	pw1, err := term.ReadPassword(int(os.Stdin.Fd()))
	fmt.Fprintln(os.Stderr)
	if err != nil {
		return "", err
	}
	fmt.Fprint(os.Stderr, "Confirm password: ")
	pw2, err := term.ReadPassword(int(os.Stdin.Fd()))
	fmt.Fprintln(os.Stderr)
	if err != nil {
		return "", err
	}
	if string(pw1) != string(pw2) {
		return "", fmt.Errorf("passwords do not match")
	}
	if len(pw1) < 10 {
		return "", fmt.Errorf("password must be at least 10 characters")
	}
	return string(pw1), nil
}

func userAdd(args []string) error {
	fs := parseUserFlags(args)
	if len(fs.positional) != 1 {
		return fmt.Errorf("usage: ferry user add <name> [--admin] [--root DIR] [--no-terminal] [--read-only] [--password-stdin] [--config FILE]")
	}
	name := fs.positional[0]
	db, err := openDBForCLIConfig(fs.config)
	if err != nil {
		return err
	}
	defer db.Close()

	pw, err := readPassword(fs.passwordStdin)
	if err != nil {
		return err
	}
	hash, err := auth.HashPassword(pw)
	if err != nil {
		return err
	}
	u := &store.User{
		Username: name, PasswordHash: hash, IsAdmin: fs.admin,
		CanTerminal: !fs.noTerminal, ReadOnly: fs.readOnly, Root: fs.root,
	}
	id, err := db.CreateUser(u)
	if err != nil {
		return fmt.Errorf("creating user: %w", err)
	}
	fmt.Fprintf(os.Stdout, "created user %q (id=%d)\n", name, id)
	return nil
}

func userPasswd(args []string) error {
	fs := parseUserFlags(args)
	if len(fs.positional) != 1 {
		return fmt.Errorf("usage: ferry user passwd <name> [--password-stdin] [--config FILE]")
	}
	name := fs.positional[0]
	db, err := openDBForCLIConfig(fs.config)
	if err != nil {
		return err
	}
	defer db.Close()
	u, err := db.GetUserByUsername(name)
	if err != nil {
		return fmt.Errorf("no such user %q", name)
	}
	pw, err := readPassword(fs.passwordStdin)
	if err != nil {
		return err
	}
	hash, err := auth.HashPassword(pw)
	if err != nil {
		return err
	}
	if err := db.SetPasswordHash(u.ID, hash); err != nil {
		return err
	}
	fmt.Fprintf(os.Stdout, "password updated for %q\n", name)
	return nil
}

func userList(args []string) error {
	fs := parseUserFlags(args)
	db, err := openDBForCLIConfig(fs.config)
	if err != nil {
		return err
	}
	defer db.Close()
	users, err := db.ListUsers()
	if err != nil {
		return err
	}
	for _, u := range users {
		flags := []string{}
		if u.IsAdmin {
			flags = append(flags, "admin")
		}
		if u.ReadOnly {
			flags = append(flags, "read-only")
		}
		if !u.CanTerminal {
			flags = append(flags, "no-terminal")
		}
		if u.TOTPEnabled {
			flags = append(flags, "totp")
		}
		fmt.Fprintf(os.Stdout, "%s\t%s\n", u.Username, strings.Join(flags, ","))
	}
	return nil
}

func userDel(args []string) error {
	fs := parseUserFlags(args)
	if len(fs.positional) != 1 {
		return fmt.Errorf("usage: ferry user del <name> [--config FILE]")
	}
	db, err := openDBForCLIConfig(fs.config)
	if err != nil {
		return err
	}
	defer db.Close()
	if err := db.DeleteUser(fs.positional[0]); err != nil {
		return fmt.Errorf("deleting user: %w", err)
	}
	fmt.Fprintf(os.Stdout, "deleted user %q\n", fs.positional[0])
	return nil
}

func userResetTOTP(args []string) error {
	fs := parseUserFlags(args)
	if len(fs.positional) != 1 {
		return fmt.Errorf("usage: ferry user reset-totp <name> [--config FILE]")
	}
	name := fs.positional[0]
	db, err := openDBForCLIConfig(fs.config)
	if err != nil {
		return err
	}
	defer db.Close()
	u, err := db.GetUserByUsername(name)
	if err != nil {
		return fmt.Errorf("no such user %q", name)
	}
	if err := db.ResetTOTP(u.ID); err != nil {
		return err
	}
	fmt.Fprintf(os.Stdout, "TOTP reset for %q\n", name)
	return nil
}

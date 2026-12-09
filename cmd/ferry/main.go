// Command ferry is the self-hosted file manager server and admin CLI.
// See docs/CONFIGURATION.md for the full command and flag reference.
package main

import (
	"fmt"
	"os"
)

func main() {
	if len(os.Args) < 2 {
		usage()
		os.Exit(2)
	}
	cmd := os.Args[1]
	args := os.Args[2:]
	var err error
	switch cmd {
	case "serve":
		err = cmdServe(args)
	case "user":
		err = cmdUser(args)
	case "backup":
		err = cmdBackup(args)
	case "healthcheck":
		err = cmdHealthcheck(args)
	case "version":
		cmdVersion()
		return
	case "-h", "--help", "help":
		usage()
		return
	default:
		fmt.Fprintf(os.Stderr, "ferry: unknown command %q\n\n", cmd)
		usage()
		os.Exit(2)
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "ferry: %v\n", err)
		os.Exit(1)
	}
}

func usage() {
	fmt.Fprint(os.Stderr, `Usage:
  ferry serve [--config FILE]
  ferry user add <name> [--admin] [--root DIR] [--no-terminal] [--read-only] [--password-stdin] [--config FILE]
  ferry user passwd <name> [--password-stdin] [--config FILE]
  ferry user list [--config FILE]
  ferry user del <name> [--config FILE]
  ferry user reset-totp <name> [--config FILE]
  ferry backup <dest.db> [--config FILE]
  ferry healthcheck [--addr host:port]
  ferry version
`)
}

package main

import (
	"fmt"
	"io"
	"net/http"
	"time"

	"github.com/jsxcultivator/ferry/internal/version"
)

func cmdBackup(args []string) error {
	configFile, rest := parseFlagConfig(args)
	_ = configFile
	if len(rest) != 1 {
		return fmt.Errorf("usage: ferry backup <dest.db> [--config FILE]")
	}
	db, _, err := openDBForCLI(args)
	if err != nil {
		return err
	}
	defer db.Close()
	if err := db.Backup(rest[0]); err != nil {
		return fmt.Errorf("backup failed: %w", err)
	}
	fmt.Printf("backed up to %s\n", rest[0])
	return nil
}

func cmdHealthcheck(args []string) error {
	addr := "127.0.0.1:8080"
	for i := 0; i < len(args); i++ {
		if args[i] == "--addr" && i+1 < len(args) {
			addr = args[i+1]
			i++
		}
	}
	client := &http.Client{Timeout: 5 * time.Second}
	resp, err := client.Get("http://" + addr + "/healthz")
	if err != nil {
		return fmt.Errorf("healthcheck failed: %w", err)
	}
	defer resp.Body.Close()
	io.Copy(io.Discard, resp.Body)
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("healthcheck returned status %d", resp.StatusCode)
	}
	fmt.Println("ok")
	return nil
}

func cmdVersion() {
	fmt.Println(version.Version)
}

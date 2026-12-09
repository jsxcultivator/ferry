package main

import (
	"crypto/tls"
	"fmt"
	"io"
	"net"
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
	// A wildcard bind is checked over loopback.
	if host, port, err := net.SplitHostPort(addr); err == nil && (host == "" || host == "0.0.0.0" || host == "::") {
		addr = net.JoinHostPort("127.0.0.1", port)
	}
	// Try HTTPS first (Ferry's own certificate is self-signed, and this is
	// a liveness probe against our own process, so it isn't verified),
	// then plain HTTP. Redirects are not followed.
	client := &http.Client{
		Timeout:       5 * time.Second,
		Transport:     &http.Transport{TLSClientConfig: &tls.Config{InsecureSkipVerify: true}}, //nolint:gosec // local liveness probe
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	resp, err := client.Get("https://" + addr + "/healthz")
	if err != nil {
		resp, err = client.Get("http://" + addr + "/healthz")
	}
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

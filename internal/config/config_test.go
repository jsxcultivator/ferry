package config

import (
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// clearFerryEnv unsets every FERRY_* var for the duration of the test so
// the real process environment never leaks into Load().
func clearFerryEnv(t *testing.T) {
	t.Helper()
	for _, kv := range os.Environ() {
		if strings.HasPrefix(kv, "FERRY_") {
			key := strings.SplitN(kv, "=", 2)[0]
			old, had := os.LookupEnv(key)
			os.Unsetenv(key)
			if had {
				t.Cleanup(func() { os.Setenv(key, old) })
			}
		}
	}
}

// TestDefaultsMatchDocumentedTable asserts every default in
// docs/CONFIGURATION.md is exactly what Default() produces.
func TestDefaultsMatchDocumentedTable(t *testing.T) {
	want := &Config{
		Addr:                "127.0.0.1:8080",
		DataDir:             "/var/lib/ferry",
		Root:                "/srv/ferry",
		TLSCert:             "",
		TLSKey:              "",
		SecureCookies:       "auto",
		TrustedProxies:      nil,
		Origins:             nil,
		SessionTTL:          12 * time.Hour,
		SessionIdle:         2 * time.Hour,
		LoginMaxFails:       5,
		LoginWindow:         15 * time.Minute,
		Terminal:            true,
		TerminalShell:       "/bin/bash",
		TerminalMaxPerUser:  8,
		TerminalMaxTotal:    32,
		TerminalIdleTimeout: 30 * time.Minute,
		UploadMaxBytes:      10 * 1024 * 1024 * 1024,
		UploadChunkBytes:    8 * 1024 * 1024,
		UploadTTL:           24 * time.Hour,
		EditorMaxBytes:      5 * 1024 * 1024,
		PreviewMaxBytes:     50 * 1024 * 1024,
		ExtractMaxBytes:     10 * 1024 * 1024 * 1024,
		ExtractMaxFiles:     100000,
		SearchMaxFiles:      50000,
		MaxBodyBytes:        1 * 1024 * 1024,
		LogLevel:            "info",
		LogFormat:           "text",
		AllowRoot:           false,
	}
	got := Default()
	if got.Addr != want.Addr {
		t.Errorf("Addr = %q, want %q", got.Addr, want.Addr)
	}
	if got.DataDir != want.DataDir {
		t.Errorf("DataDir = %q, want %q", got.DataDir, want.DataDir)
	}
	if got.Root != want.Root {
		t.Errorf("Root = %q, want %q", got.Root, want.Root)
	}
	if got.TLSCert != want.TLSCert || got.TLSKey != want.TLSKey {
		t.Errorf("TLSCert/TLSKey = %q/%q, want empty/empty", got.TLSCert, got.TLSKey)
	}
	if got.SecureCookies != want.SecureCookies {
		t.Errorf("SecureCookies = %q, want %q", got.SecureCookies, want.SecureCookies)
	}
	if len(got.TrustedProxies) != 0 {
		t.Errorf("TrustedProxies = %v, want empty", got.TrustedProxies)
	}
	if len(got.Origins) != 0 {
		t.Errorf("Origins = %v, want empty", got.Origins)
	}
	if got.SessionTTL != want.SessionTTL {
		t.Errorf("SessionTTL = %v, want %v", got.SessionTTL, want.SessionTTL)
	}
	if got.SessionIdle != want.SessionIdle {
		t.Errorf("SessionIdle = %v, want %v", got.SessionIdle, want.SessionIdle)
	}
	if got.LoginMaxFails != want.LoginMaxFails {
		t.Errorf("LoginMaxFails = %v, want %v", got.LoginMaxFails, want.LoginMaxFails)
	}
	if got.LoginWindow != want.LoginWindow {
		t.Errorf("LoginWindow = %v, want %v", got.LoginWindow, want.LoginWindow)
	}
	if got.Terminal != want.Terminal {
		t.Errorf("Terminal = %v, want %v", got.Terminal, want.Terminal)
	}
	if got.TerminalShell != want.TerminalShell {
		t.Errorf("TerminalShell = %q, want %q", got.TerminalShell, want.TerminalShell)
	}
	if got.TerminalMaxPerUser != want.TerminalMaxPerUser {
		t.Errorf("TerminalMaxPerUser = %v, want %v", got.TerminalMaxPerUser, want.TerminalMaxPerUser)
	}
	if got.TerminalMaxTotal != want.TerminalMaxTotal {
		t.Errorf("TerminalMaxTotal = %v, want %v", got.TerminalMaxTotal, want.TerminalMaxTotal)
	}
	if got.TerminalIdleTimeout != want.TerminalIdleTimeout {
		t.Errorf("TerminalIdleTimeout = %v, want %v", got.TerminalIdleTimeout, want.TerminalIdleTimeout)
	}
	if got.UploadMaxBytes != want.UploadMaxBytes {
		t.Errorf("UploadMaxBytes = %v, want %v", got.UploadMaxBytes, want.UploadMaxBytes)
	}
	if got.UploadChunkBytes != want.UploadChunkBytes {
		t.Errorf("UploadChunkBytes = %v, want %v", got.UploadChunkBytes, want.UploadChunkBytes)
	}
	if got.UploadTTL != want.UploadTTL {
		t.Errorf("UploadTTL = %v, want %v", got.UploadTTL, want.UploadTTL)
	}
	if got.EditorMaxBytes != want.EditorMaxBytes {
		t.Errorf("EditorMaxBytes = %v, want %v", got.EditorMaxBytes, want.EditorMaxBytes)
	}
	if got.PreviewMaxBytes != want.PreviewMaxBytes {
		t.Errorf("PreviewMaxBytes = %v, want %v", got.PreviewMaxBytes, want.PreviewMaxBytes)
	}
	if got.ExtractMaxBytes != want.ExtractMaxBytes {
		t.Errorf("ExtractMaxBytes = %v, want %v", got.ExtractMaxBytes, want.ExtractMaxBytes)
	}
	if got.ExtractMaxFiles != want.ExtractMaxFiles {
		t.Errorf("ExtractMaxFiles = %v, want %v", got.ExtractMaxFiles, want.ExtractMaxFiles)
	}
	if got.SearchMaxFiles != want.SearchMaxFiles {
		t.Errorf("SearchMaxFiles = %v, want %v", got.SearchMaxFiles, want.SearchMaxFiles)
	}
	if got.MaxBodyBytes != want.MaxBodyBytes {
		t.Errorf("MaxBodyBytes = %v, want %v", got.MaxBodyBytes, want.MaxBodyBytes)
	}
	if got.LogLevel != want.LogLevel {
		t.Errorf("LogLevel = %q, want %q", got.LogLevel, want.LogLevel)
	}
	if got.LogFormat != want.LogFormat {
		t.Errorf("LogFormat = %q, want %q", got.LogFormat, want.LogFormat)
	}
	if got.AllowRoot != want.AllowRoot {
		t.Errorf("AllowRoot = %v, want %v", got.AllowRoot, want.AllowRoot)
	}
}

func TestLoadNoFileNoEnvUsesDefaults(t *testing.T) {
	clearFerryEnv(t)
	cfg, err := Load("")
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	want := Default()
	if cfg.Addr != want.Addr || cfg.UploadMaxBytes != want.UploadMaxBytes || cfg.LogLevel != want.LogLevel {
		t.Fatalf("Load() with no file/env = %+v, want defaults %+v", cfg, want)
	}
}

func TestEnvOverridesFile(t *testing.T) {
	clearFerryEnv(t)
	dir := t.TempDir()
	cfgFile := filepath.Join(dir, "ferry.env")
	writeFile(t, cfgFile, "FERRY_ADDR=0.0.0.0:9000\nFERRY_LOG_LEVEL=debug\n")

	cfg, err := Load(cfgFile)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.Addr != "0.0.0.0:9000" {
		t.Errorf("Addr from file = %q, want 0.0.0.0:9000", cfg.Addr)
	}
	if cfg.LogLevel != "debug" {
		t.Errorf("LogLevel from file = %q, want debug", cfg.LogLevel)
	}

	// Real env must win over the file.
	t.Setenv("FERRY_ADDR", "10.0.0.1:1234")
	cfg2, err := Load(cfgFile)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg2.Addr != "10.0.0.1:1234" {
		t.Errorf("Addr = %q, want env override 10.0.0.1:1234", cfg2.Addr)
	}
	if cfg2.LogLevel != "debug" {
		t.Errorf("LogLevel = %q, want file value debug to survive", cfg2.LogLevel)
	}
}

func TestLoadFileCommentsQuotesBlankLines(t *testing.T) {
	clearFerryEnv(t)
	dir := t.TempDir()
	cfgFile := filepath.Join(dir, "ferry.env")
	content := "" +
		"# this is a comment\n" +
		"\n" +
		"   \n" +
		"FERRY_ROOT=\"/srv/data\"\n" +
		"FERRY_LOG_FORMAT=json   # trailing comment is NOT special, kept literal\n" +
		"FERRY_LOG_LEVEL=warn\n"
	// Note: the trailing "# trailing comment" text is NOT stripped by the
	// parser (only whole-line comments are); so avoid asserting on that
	// field's exact value beyond it containing the literal text, to not
	// depend on behavior we are not asked to add. Use a clean line instead.
	content = "" +
		"# this is a comment\n" +
		"\n" +
		"   \n" +
		"FERRY_ROOT=\"/srv/data\"\n" +
		"FERRY_LOG_FORMAT=json\n" +
		"FERRY_LOG_LEVEL=warn\n"
	writeFile(t, cfgFile, content)

	cfg, err := Load(cfgFile)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.Root != "/srv/data" {
		t.Errorf("Root = %q, want /srv/data (quotes stripped)", cfg.Root)
	}
	if cfg.LogFormat != "json" {
		t.Errorf("LogFormat = %q, want json", cfg.LogFormat)
	}
	if cfg.LogLevel != "warn" {
		t.Errorf("LogLevel = %q, want warn", cfg.LogLevel)
	}
}

func TestLoadFileInvalidLineReportsLineNumber(t *testing.T) {
	clearFerryEnv(t)
	dir := t.TempDir()
	cfgFile := filepath.Join(dir, "ferry.env")
	writeFile(t, cfgFile, "FERRY_ROOT=/srv/ferry\nTHIS LINE HAS NO EQUALS\nFERRY_LOG_LEVEL=warn\n")

	_, err := Load(cfgFile)
	if err == nil {
		t.Fatal("Load: expected error for invalid config line, got nil")
	}
	if !strings.Contains(err.Error(), "line 2") {
		t.Errorf("error = %q, want it to mention line 2", err.Error())
	}
}

func TestLoadFileMissingFileErrors(t *testing.T) {
	clearFerryEnv(t)
	_, err := Load(filepath.Join(t.TempDir(), "does-not-exist.env"))
	if err == nil {
		t.Fatal("Load: expected error for missing config file")
	}
}

func TestParseSize(t *testing.T) {
	cases := []struct {
		in      string
		want    int64
		wantErr bool
	}{
		{"5M", 5 * 1024 * 1024, false},
		{"10G", 10 * 1024 * 1024 * 1024, false},
		{"0", 0, false},
		{"1024", 1024, false},
		{"8K", 8 * 1024, false},
		{"  5M  ", 5 * 1024 * 1024, false},
		{"", 0, true},
		{"bad", 0, true},
		{"M", 0, true},
		{"5X", 0, true},
		{"5.5M", 0, true},
	}
	for _, tc := range cases {
		got, err := ParseSize(tc.in)
		if tc.wantErr {
			if err == nil {
				t.Errorf("ParseSize(%q) = %d, nil; want error", tc.in, got)
			}
			continue
		}
		if err != nil {
			t.Errorf("ParseSize(%q) unexpected error: %v", tc.in, err)
			continue
		}
		if got != tc.want {
			t.Errorf("ParseSize(%q) = %d, want %d", tc.in, got, tc.want)
		}
	}
}

func TestDurationParsingViaLoad(t *testing.T) {
	clearFerryEnv(t)
	t.Setenv("FERRY_SESSION_TTL", "30m")
	t.Setenv("FERRY_SESSION_IDLE", "1h30m")
	cfg, err := Load("")
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.SessionTTL != 30*time.Minute {
		t.Errorf("SessionTTL = %v, want 30m", cfg.SessionTTL)
	}
	if cfg.SessionIdle != 90*time.Minute {
		t.Errorf("SessionIdle = %v, want 1h30m", cfg.SessionIdle)
	}

	t.Setenv("FERRY_SESSION_TTL", "not-a-duration")
	if _, err := Load(""); err == nil {
		t.Error("Load: expected error for invalid duration")
	}
}

func TestValidateBadAddr(t *testing.T) {
	clearFerryEnv(t)
	t.Setenv("FERRY_ADDR", "not a valid addr")
	if _, err := Load(""); err == nil {
		t.Error("Load: expected error for invalid FERRY_ADDR")
	}
}

func TestValidateEmptyAddr(t *testing.T) {
	cfg := Default()
	cfg.Addr = ""
	if err := cfg.Validate(); err == nil {
		t.Error("Validate: expected error for empty Addr")
	}
}

func TestValidateEmptyRoot(t *testing.T) {
	cfg := Default()
	cfg.Root = ""
	if err := cfg.Validate(); err == nil {
		t.Error("Validate: expected error for empty Root")
	}
}

func TestValidateEmptyDataDir(t *testing.T) {
	cfg := Default()
	cfg.DataDir = ""
	if err := cfg.Validate(); err == nil {
		t.Error("Validate: expected error for empty DataDir")
	}
}

func TestValidateTLSCertWithoutKey(t *testing.T) {
	cfg := Default()
	cfg.TLSCert = "/etc/ferry/cert.pem"
	cfg.TLSKey = ""
	if err := cfg.Validate(); err == nil {
		t.Error("Validate: expected error for TLS cert set without key")
	}
}

func TestValidateTLSKeyWithoutCert(t *testing.T) {
	cfg := Default()
	cfg.TLSKey = "/etc/ferry/key.pem"
	cfg.TLSCert = ""
	if err := cfg.Validate(); err == nil {
		t.Error("Validate: expected error for TLS key set without cert")
	}
}

func TestValidateTLSBothSetOK(t *testing.T) {
	cfg := Default()
	cfg.TLSCert = "/etc/ferry/cert.pem"
	cfg.TLSKey = "/etc/ferry/key.pem"
	if err := cfg.Validate(); err != nil {
		t.Errorf("Validate: unexpected error with both TLS cert/key set: %v", err)
	}
}

func TestValidateBadSecureCookies(t *testing.T) {
	cfg := Default()
	cfg.SecureCookies = "sometimes"
	if err := cfg.Validate(); err == nil {
		t.Error("Validate: expected error for invalid FERRY_SECURE_COOKIES")
	}
}

func TestValidateBadLogLevel(t *testing.T) {
	cfg := Default()
	cfg.LogLevel = "verbose"
	if err := cfg.Validate(); err == nil {
		t.Error("Validate: expected error for invalid FERRY_LOG_LEVEL")
	}
}

func TestValidateBadLogFormat(t *testing.T) {
	cfg := Default()
	cfg.LogFormat = "xml"
	if err := cfg.Validate(); err == nil {
		t.Error("Validate: expected error for invalid FERRY_LOG_FORMAT")
	}
}

func TestValidateNonPositiveCaps(t *testing.T) {
	cfg := Default()
	cfg.LoginMaxFails = 0
	if err := cfg.Validate(); err == nil {
		t.Error("Validate: expected error for non-positive LoginMaxFails")
	}

	cfg = Default()
	cfg.TerminalMaxPerUser = 0
	if err := cfg.Validate(); err == nil {
		t.Error("Validate: expected error for non-positive TerminalMaxPerUser")
	}

	cfg = Default()
	cfg.TerminalMaxTotal = -1
	if err := cfg.Validate(); err == nil {
		t.Error("Validate: expected error for non-positive TerminalMaxTotal")
	}
}

func TestTrustedProxiesParsing(t *testing.T) {
	clearFerryEnv(t)
	t.Setenv("FERRY_TRUSTED_PROXIES", "127.0.0.1/32, ::1/128")
	cfg, err := Load("")
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if len(cfg.TrustedProxies) != 2 {
		t.Fatalf("TrustedProxies = %v, want 2 entries", cfg.TrustedProxies)
	}
	if !cfg.IsTrustedProxy(net.ParseIP("127.0.0.1")) {
		t.Error("IsTrustedProxy(127.0.0.1) = false, want true")
	}
	if cfg.IsTrustedProxy(net.ParseIP("8.8.8.8")) {
		t.Error("IsTrustedProxy(8.8.8.8) = true, want false")
	}
}

func TestTrustedProxiesBadCIDR(t *testing.T) {
	clearFerryEnv(t)
	t.Setenv("FERRY_TRUSTED_PROXIES", "not-a-cidr")
	if _, err := Load(""); err == nil {
		t.Error("Load: expected error for invalid FERRY_TRUSTED_PROXIES CIDR")
	}
}

func TestOriginsParsing(t *testing.T) {
	clearFerryEnv(t)
	t.Setenv("FERRY_ORIGINS", "https://a.example.com, https://b.example.com")
	cfg, err := Load("")
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if len(cfg.Origins) != 2 || cfg.Origins[0] != "https://a.example.com" || cfg.Origins[1] != "https://b.example.com" {
		t.Errorf("Origins = %v, want [https://a.example.com https://b.example.com]", cfg.Origins)
	}
}

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(content), 0600); err != nil {
		t.Fatalf("writing %s: %v", path, err)
	}
}

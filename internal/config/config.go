// Package config loads and validates ferry's configuration from a file and
// the environment. Environment variables always override the file.
package config

import (
	"bufio"
	"fmt"
	"net"
	"os"
	"strconv"
	"strings"
	"time"
)

// Config holds every tunable described in docs/CONFIGURATION.md.
type Config struct {
	Addr    string
	DataDir string
	Root    string
	TLSCert string
	TLSKey  string
	TLS     string // "auto" | "self-signed" | "off"

	ACMEEmail      string
	ACMEDirectory  string
	DomainHTTPS    int
	DomainHTTP     int
	SecureCookies  string // "auto" | "true" | "false"
	TrustedProxies []*net.IPNet
	Origins        []string

	SessionTTL  time.Duration
	SessionIdle time.Duration

	LoginMaxFails int
	LoginWindow   time.Duration

	Terminal            bool
	TerminalShell       string
	TerminalMaxPerUser  int
	TerminalMaxTotal    int
	TerminalIdleTimeout time.Duration

	UploadMaxBytes   int64
	UploadChunkBytes int64
	UploadTTL        time.Duration

	EditorMaxBytes  int64
	PreviewMaxBytes int64

	ExtractMaxBytes int64
	ExtractMaxFiles int

	SearchMaxFiles int

	MaxBodyBytes int64

	LogLevel  string
	LogFormat string

	AllowRoot bool
}

// Default returns the configuration with every documented default applied.
func Default() *Config {
	return &Config{
		Addr:                "127.0.0.1:8080",
		DataDir:             "/var/lib/ferry",
		Root:                "/srv/ferry",
		SecureCookies:       "auto",
		TLS:                 "auto",
		DomainHTTPS:         443,
		DomainHTTP:          80,
		SessionTTL:          12 * time.Hour,
		SessionIdle:         2 * time.Hour,
		LoginMaxFails:       5,
		LoginWindow:         15 * time.Minute,
		Terminal:            true,
		TerminalShell:       "/bin/bash",
		TerminalMaxPerUser:  8,
		TerminalMaxTotal:    32,
		TerminalIdleTimeout: 30 * time.Minute,
		UploadMaxBytes:      10 * gib,
		UploadChunkBytes:    8 * mib,
		UploadTTL:           24 * time.Hour,
		EditorMaxBytes:      5 * mib,
		PreviewMaxBytes:     50 * mib,
		ExtractMaxBytes:     10 * gib,
		ExtractMaxFiles:     100000,
		SearchMaxFiles:      50000,
		MaxBodyBytes:        1 * mib,
		LogLevel:            "info",
		LogFormat:           "text",
	}
}

const (
	kib = int64(1024)
	mib = 1024 * kib
	gib = 1024 * mib
)

// ParseSize parses an integer byte count with optional K/M/G (binary) suffix.
func ParseSize(s string) (int64, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0, fmt.Errorf("empty size")
	}
	mult := int64(1)
	switch s[len(s)-1] {
	case 'K', 'k':
		mult = kib
		s = s[:len(s)-1]
	case 'M', 'm':
		mult = mib
		s = s[:len(s)-1]
	case 'G', 'g':
		mult = gib
		s = s[:len(s)-1]
	}
	n, err := strconv.ParseInt(strings.TrimSpace(s), 10, 64)
	if err != nil {
		return 0, fmt.Errorf("invalid size %q: %w", s, err)
	}
	return n * mult, nil
}

// envMap is the subset of os.Getenv/LookupEnv ferry needs; split out so tests
// can supply a fake environment on top of a file.
type envMap map[string]string

// LoadFile reads a KEY=VALUE file (# comments, blank lines ignored).
func loadFile(path string) (envMap, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	out := envMap{}
	sc := bufio.NewScanner(f)
	lineNo := 0
	for sc.Scan() {
		lineNo++
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		eq := strings.IndexByte(line, '=')
		if eq < 0 {
			return nil, fmt.Errorf("line %d: invalid syntax, expected KEY=VALUE: %q", lineNo, line)
		}
		key := strings.TrimSpace(line[:eq])
		if key == "" {
			return nil, fmt.Errorf("line %d: empty key: %q", lineNo, line)
		}
		val := strings.TrimSpace(line[eq+1:])
		val = strings.Trim(val, `"`)
		out[key] = val
	}
	if err := sc.Err(); err != nil {
		return nil, err
	}
	return out, nil
}

// Load builds a Config from defaults, then the optional file, then the real
// process environment (which always wins).
func Load(configFile string) (*Config, error) {
	cfg := Default()
	fileEnv := envMap{}
	if configFile != "" {
		fe, err := loadFile(configFile)
		if err != nil {
			return nil, fmt.Errorf("reading config file %s: %w", configFile, err)
		}
		fileEnv = fe
	}
	get := func(key string) (string, bool) {
		if v, ok := os.LookupEnv(key); ok {
			return v, true
		}
		if v, ok := fileEnv[key]; ok {
			return v, true
		}
		return "", false
	}

	if v, ok := get("FERRY_ADDR"); ok {
		cfg.Addr = v
	}
	if v, ok := get("FERRY_DATA_DIR"); ok {
		cfg.DataDir = v
	}
	if v, ok := get("FERRY_ROOT"); ok {
		cfg.Root = v
	}
	if v, ok := get("FERRY_TLS_CERT"); ok {
		cfg.TLSCert = v
	}
	if v, ok := get("FERRY_TLS_KEY"); ok {
		cfg.TLSKey = v
	}
	if v, ok := get("FERRY_TLS"); ok && v != "" {
		cfg.TLS = v
	}
	if v, ok := get("FERRY_ACME_EMAIL"); ok {
		cfg.ACMEEmail = v
	}
	if v, ok := get("FERRY_ACME_DIRECTORY"); ok {
		cfg.ACMEDirectory = v
	}
	if v, ok := get("FERRY_SECURE_COOKIES"); ok {
		cfg.SecureCookies = v
	}
	if v, ok := get("FERRY_TRUSTED_PROXIES"); ok && v != "" {
		for _, c := range strings.Split(v, ",") {
			c = strings.TrimSpace(c)
			if c == "" {
				continue
			}
			_, ipnet, err := net.ParseCIDR(c)
			if err != nil {
				return nil, fmt.Errorf("FERRY_TRUSTED_PROXIES: invalid CIDR %q: %w", c, err)
			}
			cfg.TrustedProxies = append(cfg.TrustedProxies, ipnet)
		}
	}
	if v, ok := get("FERRY_ORIGINS"); ok && v != "" {
		for _, o := range strings.Split(v, ",") {
			o = strings.TrimSpace(o)
			if o != "" {
				cfg.Origins = append(cfg.Origins, o)
			}
		}
	}

	var err error
	if cfg.SessionTTL, err = dur(get, "FERRY_SESSION_TTL", cfg.SessionTTL); err != nil {
		return nil, err
	}
	if cfg.SessionIdle, err = dur(get, "FERRY_SESSION_IDLE", cfg.SessionIdle); err != nil {
		return nil, err
	}
	if v, ok := get("FERRY_LOGIN_MAX_FAILS"); ok {
		n, err := strconv.Atoi(v)
		if err != nil {
			return nil, fmt.Errorf("FERRY_LOGIN_MAX_FAILS: %w", err)
		}
		cfg.LoginMaxFails = n
	}
	if cfg.LoginWindow, err = dur(get, "FERRY_LOGIN_WINDOW", cfg.LoginWindow); err != nil {
		return nil, err
	}
	if v, ok := get("FERRY_TERMINAL"); ok {
		cfg.Terminal = parseBool(v, cfg.Terminal)
	}
	if v, ok := get("FERRY_TERMINAL_SHELL"); ok {
		cfg.TerminalShell = v
	}
	if cfg.TerminalMaxPerUser, err = intVal(get, "FERRY_TERMINAL_MAX_PER_USER", cfg.TerminalMaxPerUser); err != nil {
		return nil, err
	}
	if cfg.TerminalMaxTotal, err = intVal(get, "FERRY_TERMINAL_MAX_TOTAL", cfg.TerminalMaxTotal); err != nil {
		return nil, err
	}
	if cfg.TerminalIdleTimeout, err = dur(get, "FERRY_TERMINAL_IDLE_TIMEOUT", cfg.TerminalIdleTimeout); err != nil {
		return nil, err
	}
	if cfg.UploadMaxBytes, err = sizeVal(get, "FERRY_UPLOAD_MAX_BYTES", cfg.UploadMaxBytes); err != nil {
		return nil, err
	}
	if cfg.UploadChunkBytes, err = sizeVal(get, "FERRY_UPLOAD_CHUNK_BYTES", cfg.UploadChunkBytes); err != nil {
		return nil, err
	}
	if cfg.UploadTTL, err = dur(get, "FERRY_UPLOAD_TTL", cfg.UploadTTL); err != nil {
		return nil, err
	}
	if cfg.EditorMaxBytes, err = sizeVal(get, "FERRY_EDITOR_MAX_BYTES", cfg.EditorMaxBytes); err != nil {
		return nil, err
	}
	if cfg.PreviewMaxBytes, err = sizeVal(get, "FERRY_PREVIEW_MAX_BYTES", cfg.PreviewMaxBytes); err != nil {
		return nil, err
	}
	if cfg.ExtractMaxBytes, err = sizeVal(get, "FERRY_EXTRACT_MAX_BYTES", cfg.ExtractMaxBytes); err != nil {
		return nil, err
	}
	if cfg.ExtractMaxFiles, err = intVal(get, "FERRY_EXTRACT_MAX_FILES", cfg.ExtractMaxFiles); err != nil {
		return nil, err
	}
	if cfg.SearchMaxFiles, err = intVal(get, "FERRY_SEARCH_MAX_FILES", cfg.SearchMaxFiles); err != nil {
		return nil, err
	}
	if cfg.MaxBodyBytes, err = sizeVal(get, "FERRY_MAX_BODY_BYTES", cfg.MaxBodyBytes); err != nil {
		return nil, err
	}
	if cfg.DomainHTTPS, err = intVal(get, "FERRY_DOMAIN_HTTPS_PORT", cfg.DomainHTTPS); err != nil {
		return nil, err
	}
	if cfg.DomainHTTP, err = intVal(get, "FERRY_DOMAIN_HTTP_PORT", cfg.DomainHTTP); err != nil {
		return nil, err
	}
	if v, ok := get("FERRY_LOG_LEVEL"); ok {
		cfg.LogLevel = v
	}
	if v, ok := get("FERRY_LOG_FORMAT"); ok {
		cfg.LogFormat = v
	}
	if v, ok := get("FERRY_ALLOW_ROOT"); ok {
		cfg.AllowRoot = parseBool(v, false)
	}

	if err := cfg.Validate(); err != nil {
		return nil, err
	}
	return cfg, nil
}

func dur(get func(string) (string, bool), key string, def time.Duration) (time.Duration, error) {
	v, ok := get(key)
	if !ok {
		return def, nil
	}
	d, err := time.ParseDuration(v)
	if err != nil {
		return 0, fmt.Errorf("%s: invalid duration %q: %w", key, v, err)
	}
	return d, nil
}

func sizeVal(get func(string) (string, bool), key string, def int64) (int64, error) {
	v, ok := get(key)
	if !ok {
		return def, nil
	}
	n, err := ParseSize(v)
	if err != nil {
		return 0, fmt.Errorf("%s: %w", key, err)
	}
	return n, nil
}

func intVal(get func(string) (string, bool), key string, def int) (int, error) {
	v, ok := get(key)
	if !ok {
		return def, nil
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		return 0, fmt.Errorf("%s: invalid int %q: %w", key, v, err)
	}
	return n, nil
}

func parseBool(v string, def bool) bool {
	b, err := strconv.ParseBool(v)
	if err != nil {
		return def
	}
	return b
}

// Validate checks invariants and returns a helpful error naming the field.
func (c *Config) Validate() error {
	if c.Addr == "" {
		return fmt.Errorf("FERRY_ADDR must not be empty")
	}
	if _, _, err := net.SplitHostPort(c.Addr); err != nil {
		return fmt.Errorf("FERRY_ADDR invalid %q: %w", c.Addr, err)
	}
	if c.Root == "" {
		return fmt.Errorf("FERRY_ROOT must not be empty")
	}
	if c.DataDir == "" {
		return fmt.Errorf("FERRY_DATA_DIR must not be empty")
	}
	switch c.SecureCookies {
	case "auto", "true", "false":
	default:
		return fmt.Errorf("FERRY_SECURE_COOKIES must be auto, true or false, got %q", c.SecureCookies)
	}
	switch c.TLS {
	case "auto", "self-signed", "off":
	default:
		return fmt.Errorf("FERRY_TLS must be auto, self-signed or off, got %q", c.TLS)
	}
	if (c.TLSCert == "") != (c.TLSKey == "") {
		return fmt.Errorf("FERRY_TLS_CERT and FERRY_TLS_KEY must both be set or both empty")
	}
	switch c.LogLevel {
	case "debug", "info", "warn", "error":
	default:
		return fmt.Errorf("FERRY_LOG_LEVEL must be one of debug,info,warn,error, got %q", c.LogLevel)
	}
	switch c.LogFormat {
	case "text", "json":
	default:
		return fmt.Errorf("FERRY_LOG_FORMAT must be text or json, got %q", c.LogFormat)
	}
	if c.LoginMaxFails <= 0 {
		return fmt.Errorf("FERRY_LOGIN_MAX_FAILS must be positive")
	}
	if c.TerminalMaxPerUser <= 0 || c.TerminalMaxTotal <= 0 {
		return fmt.Errorf("terminal caps must be positive")
	}
	return nil
}

// IsTrustedProxy reports whether ip is within a configured trusted proxy CIDR.
func (c *Config) IsTrustedProxy(ip net.IP) bool {
	for _, n := range c.TrustedProxies {
		if n.Contains(ip) {
			return true
		}
	}
	return false
}

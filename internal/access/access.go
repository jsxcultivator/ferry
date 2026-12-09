// Package access decides how Ferry is reached from outside: plain HTTP
// on localhost, HTTPS with a self-signed certificate on the server's IP,
// or HTTPS with a Let's Encrypt certificate for a custom domain that an
// admin sets in the web interface. The domain needs no restart: setting
// it opens ports 443 (and 80, for the challenge and http->https
// redirects) and fetches a certificate in the background.
package access

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"golang.org/x/crypto/acme"
	"golang.org/x/crypto/acme/autocert"
)

// Settings is the slice of the store the manager needs.
type Settings interface {
	GetSetting(key string) (string, bool, error)
	SetSetting(key, value string) error
	DeleteSetting(key string) error
}

const settingDomain = "access.domain"

// TLS modes.
const (
	ModeOff        = "off"         // plain HTTP (localhost, or behind a reverse proxy)
	ModeSelfSigned = "self-signed" // HTTPS with a certificate Ferry made itself
	ModeFiles      = "files"       // HTTPS with FERRY_TLS_CERT / FERRY_TLS_KEY
)

// Domain states.
const (
	StateNone    = ""
	StateIssuing = "issuing"
	StateActive  = "active"
	StateError   = "error"
)

// Options configure a Manager.
type Options struct {
	DataDir       string
	Addr          string // FERRY_ADDR
	TLS           string // FERRY_TLS: auto | self-signed | off
	CertFile      string
	KeyFile       string
	ACMEDirectory string // empty = Let's Encrypt production
	ACMEEmail     string
	HTTPSPort     int // port for the custom domain, normally 443
	HTTPPort      int // port for challenges + redirects, normally 80
	Settings      Settings
	Log           *slog.Logger
}

// Manager owns certificates and the extra listeners for a custom domain.
type Manager struct {
	opt     Options
	mode    string
	self    *SelfSigned
	file    *tls.Certificate
	acm     *autocert.Manager
	handler http.Handler

	mu        sync.Mutex
	domain    string
	state     string
	errMsg    string
	notAfter  time.Time
	https     *http.Server
	http      *http.Server
	httpErr   string
	issueStep int // bumps on every SetDomain so stale issuers stop writing
}

// New prepares certificates for the configured mode. Call Start once the
// app handler exists.
func New(opt Options) (*Manager, error) {
	if opt.Log == nil {
		opt.Log = slog.Default()
	}
	if opt.HTTPSPort == 0 {
		opt.HTTPSPort = 443
	}
	if opt.HTTPPort == 0 {
		opt.HTTPPort = 80
	}
	m := &Manager{opt: opt}
	m.mode = ResolveMode(opt.TLS, opt.Addr, opt.CertFile != "")

	switch m.mode {
	case ModeFiles:
		c, err := tls.LoadX509KeyPair(opt.CertFile, opt.KeyFile)
		if err != nil {
			return nil, fmt.Errorf("loading FERRY_TLS_CERT/FERRY_TLS_KEY: %w", err)
		}
		m.file = &c
	case ModeSelfSigned:
		names := append(LocalIPs(), "127.0.0.1", "::1", "localhost")
		if h, err := os.Hostname(); err == nil && h != "" {
			names = append(names, h)
		}
		s, err := LoadOrCreateSelfSigned(filepath.Join(opt.DataDir, "tls"), names)
		if err != nil {
			return nil, fmt.Errorf("preparing self-signed certificate: %w", err)
		}
		m.self = s
	}

	client := &acme.Client{DirectoryURL: opt.ACMEDirectory}
	if client.DirectoryURL == "" {
		client.DirectoryURL = autocert.DefaultACMEDirectory
	}
	m.acm = &autocert.Manager{
		Prompt:     autocert.AcceptTOS,
		Cache:      autocert.DirCache(filepath.Join(opt.DataDir, "acme")),
		HostPolicy: m.hostPolicy,
		Email:      opt.ACMEEmail,
		Client:     client,
	}
	return m, nil
}

// ResolveMode turns FERRY_TLS into a concrete mode. "auto" means: use the
// given certificate files if any; plain HTTP on a loopback address (a
// reverse proxy or SSH tunnel provides transport security); otherwise a
// self-signed certificate, so a public address never speaks plain HTTP.
func ResolveMode(setting, addr string, haveFiles bool) string {
	switch setting {
	case ModeOff:
		return ModeOff
	case ModeSelfSigned:
		if haveFiles {
			return ModeFiles
		}
		return ModeSelfSigned
	}
	if haveFiles {
		return ModeFiles
	}
	host, _, err := net.SplitHostPort(addr)
	if err == nil && isLoopbackHost(host) {
		return ModeOff
	}
	return ModeSelfSigned
}

func isLoopbackHost(host string) bool {
	if host == "localhost" {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

// Mode reports the TLS mode of the main listener.
func (m *Manager) Mode() string { return m.mode }

// Fingerprint returns the self-signed certificate's SHA-256 fingerprint.
func (m *Manager) Fingerprint() string {
	if m.self == nil {
		return ""
	}
	return m.self.Fingerprint
}

// Start remembers the handler for the domain listeners and re-activates a
// domain saved by an earlier run. Failures are reported through Status,
// never fatal: the main address keeps working.
func (m *Manager) Start(h http.Handler) {
	m.handler = h
	d, ok, err := m.opt.Settings.GetSetting(settingDomain)
	if err != nil || !ok || d == "" {
		return
	}
	if err := m.activate(d); err != nil {
		m.opt.Log.Warn("custom domain unavailable", "domain", d, "err", err)
	}
}

// MainTLSConfig is the TLS config for FERRY_ADDR, or nil in ModeOff.
func (m *Manager) MainTLSConfig() *tls.Config {
	if m.mode == ModeOff {
		return nil
	}
	return &tls.Config{
		MinVersion: tls.VersionTLS12,
		NextProtos: []string{"h2", "http/1.1"},
		GetCertificate: func(hello *tls.ClientHelloInfo) (*tls.Certificate, error) {
			if c := m.domainCert(hello); c != nil {
				return c, nil
			}
			return m.fallbackCert(), nil
		},
	}
}

// domainCert returns the custom-domain certificate when the client asked
// for that name and the certificate is already issued. It never starts an
// issuance from inside a handshake on the main port.
func (m *Manager) domainCert(hello *tls.ClientHelloInfo) *tls.Certificate {
	m.mu.Lock()
	d, st := m.domain, m.state
	m.mu.Unlock()
	if d == "" || st != StateActive || !strings.EqualFold(hello.ServerName, d) {
		return nil
	}
	c, err := m.acm.GetCertificate(hello)
	if err != nil {
		return nil
	}
	return c
}

func (m *Manager) fallbackCert() *tls.Certificate {
	if m.file != nil {
		return m.file
	}
	if m.self != nil {
		return &m.self.Cert
	}
	return nil
}

func (m *Manager) hostPolicy(_ context.Context, host string) error {
	m.mu.Lock()
	d := m.domain
	m.mu.Unlock()
	if d != "" && strings.EqualFold(host, d) {
		return nil
	}
	return fmt.Errorf("host %q is not configured in Ferry", host)
}

// DomainError is a problem the admin can fix (DNS, firewall, ports).
type DomainError struct {
	Code    string // invalid | dns_missing | dns_mismatch | port_in_use
	Message string
	// Overridable errors can be bypassed with force (NAT, proxied DNS).
	Overridable bool
}

func (e *DomainError) Error() string { return e.Message }

var domainRe = regexp.MustCompile(`^([a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?\.)+[a-z0-9][a-z0-9-]{0,61}[a-z0-9]$`)

// NormalizeDomain accepts what people paste ("https://Files.Example.com/")
// and returns "files.example.com", or a DomainError.
func NormalizeDomain(in string) (string, error) {
	d := strings.TrimSpace(strings.ToLower(in))
	d = strings.TrimPrefix(d, "https://")
	d = strings.TrimPrefix(d, "http://")
	if i := strings.IndexAny(d, "/?#"); i >= 0 {
		d = d[:i]
	}
	if h, _, err := net.SplitHostPort(d); err == nil {
		d = h
	}
	d = strings.TrimSuffix(d, ".")
	if d == "" {
		return "", &DomainError{Code: "invalid", Message: "Enter a domain name, like files.example.com."}
	}
	if net.ParseIP(d) != nil {
		return "", &DomainError{Code: "invalid", Message: "That's an IP address. Ferry already answers on its IP; enter a domain name instead."}
	}
	if len(d) > 253 || !domainRe.MatchString(d) || !strings.Contains(d, ".") {
		return "", &DomainError{Code: "invalid", Message: fmt.Sprintf("%q isn't a valid domain name.", in)}
	}
	if _, err := strconv.Atoi(d[strings.LastIndexByte(d, '.')+1:]); err == nil {
		return "", &DomainError{Code: "invalid", Message: fmt.Sprintf("%q isn't a valid domain name.", in)}
	}
	return d, nil
}

// CheckDNS verifies the domain resolves to one of this server's public
// addresses. With no detectable public address (NAT) it only checks that
// the name resolves.
func CheckDNS(ctx context.Context, domain string, public []string) error {
	ctx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	addrs, err := net.DefaultResolver.LookupIPAddr(ctx, domain)
	want := "this server's IP address"
	if len(public) > 0 {
		want = strings.Join(public, " or ")
	}
	if err != nil || len(addrs) == 0 {
		return &DomainError{Code: "dns_missing", Overridable: false, Message: fmt.Sprintf(
			"%s doesn't point anywhere yet. At your DNS provider, add an A record for %s pointing to %s. DNS changes can take a few minutes to show up.",
			domain, domain, want)}
	}
	if len(public) == 0 {
		return nil
	}
	var got []string
	for _, a := range addrs {
		got = append(got, a.IP.String())
		for _, p := range public {
			if a.IP.Equal(net.ParseIP(p)) {
				return nil
			}
		}
	}
	return &DomainError{Code: "dns_mismatch", Overridable: true, Message: fmt.Sprintf(
		"%s points to %s, but this server is %s. Change the A record to %s. If you use Cloudflare, set the record to \"DNS only\" (grey cloud).",
		domain, strings.Join(got, ", "), want, want)}
}

// SetDomain validates, saves and activates a custom domain. With force,
// a DNS mismatch is accepted (for NAT or proxied setups).
func (m *Manager) SetDomain(ctx context.Context, input string, force bool) error {
	d, err := NormalizeDomain(input)
	if err != nil {
		return err
	}
	if err := CheckDNS(ctx, d, PublicIPs()); err != nil {
		var de *DomainError
		if !(force && errors.As(err, &de) && de.Overridable) {
			return err
		}
	}
	if err := m.activate(d); err != nil {
		return err
	}
	return m.opt.Settings.SetSetting(settingDomain, d)
}

// ClearDomain stops serving the custom domain. Ferry stays reachable on
// its main address.
func (m *Manager) ClearDomain() error {
	m.mu.Lock()
	m.domain, m.state, m.errMsg, m.notAfter, m.httpErr = "", StateNone, "", time.Time{}, ""
	m.issueStep++
	https, plain := m.https, m.http
	m.https, m.http = nil, nil
	m.mu.Unlock()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if https != nil {
		_ = https.Shutdown(ctx)
	}
	if plain != nil {
		_ = plain.Shutdown(ctx)
	}
	return m.opt.Settings.DeleteSetting(settingDomain)
}

// activate opens the domain listeners (if not open yet) and starts
// fetching a certificate in the background.
func (m *Manager) activate(d string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.handler == nil {
		return errors.New("access manager not started")
	}
	if m.https == nil {
		ln, err := listenPublic(m.opt.HTTPSPort)
		if err != nil {
			m.domain, m.state = d, StateError
			m.errMsg = portMessage(m.opt.HTTPSPort, err)
			return &DomainError{Code: "port_in_use", Message: m.errMsg}
		}
		srv := &http.Server{
			Handler:           m.handler,
			ReadHeaderTimeout: 10 * time.Second,
			IdleTimeout:       120 * time.Second,
			TLSConfig: &tls.Config{
				MinVersion:     tls.VersionTLS12,
				NextProtos:     []string{"h2", "http/1.1", acme.ALPNProto},
				GetCertificate: m.getCert443,
			},
		}
		m.https = srv
		go func() {
			if err := srv.ServeTLS(ln, "", ""); err != nil && !errors.Is(err, http.ErrServerClosed) {
				m.opt.Log.Error("custom domain https listener stopped", "err", err)
			}
		}()
	}
	if m.http == nil {
		m.httpErr = ""
		if ln, err := listenPublic(m.opt.HTTPPort); err != nil {
			// Not fatal: Let's Encrypt can still validate over 443
			// (tls-alpn-01). Only the http:// redirect is lost.
			m.httpErr = portMessage(m.opt.HTTPPort, err)
		} else {
			srv := &http.Server{
				Handler:           m.acm.HTTPHandler(RedirectToHTTPS()),
				ReadHeaderTimeout: 10 * time.Second,
			}
			m.http = srv
			go func() {
				if err := srv.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
					m.opt.Log.Error("custom domain http listener stopped", "err", err)
				}
			}()
		}
	}
	m.domain, m.state, m.errMsg, m.notAfter = d, StateIssuing, "", time.Time{}
	m.issueStep++
	go m.issue(d, m.issueStep)
	return nil
}

func (m *Manager) getCert443(hello *tls.ClientHelloInfo) (*tls.Certificate, error) {
	m.mu.Lock()
	d := m.domain
	m.mu.Unlock()
	challenge := false
	for _, p := range hello.SupportedProtos {
		if p == acme.ALPNProto {
			challenge = true
		}
	}
	if challenge || (d != "" && strings.EqualFold(hello.ServerName, d)) {
		return m.acm.GetCertificate(hello)
	}
	if c := m.fallbackCert(); c != nil {
		return c, nil
	}
	return nil, errors.New("no certificate for this name")
}

func (m *Manager) issue(d string, step int) {
	hello := &tls.ClientHelloInfo{
		ServerName:       d,
		SignatureSchemes: []tls.SignatureScheme{tls.ECDSAWithP256AndSHA256},
		SupportedCurves:  []tls.CurveID{tls.CurveP256},
		CipherSuites:     []uint16{tls.TLS_ECDHE_ECDSA_WITH_AES_128_GCM_SHA256},
	}
	cert, err := m.acm.GetCertificate(hello)
	m.mu.Lock()
	defer m.mu.Unlock()
	if step != m.issueStep {
		return
	}
	if err != nil {
		m.state = StateError
		m.errMsg = acmeMessage(err)
		m.opt.Log.Warn("certificate request failed", "domain", d, "err", err)
		return
	}
	m.state, m.errMsg = StateActive, ""
	if cert.Leaf != nil {
		m.notAfter = cert.Leaf.NotAfter
	}
	m.opt.Log.Info("custom domain is live", "domain", d)
}

// Shutdown stops the domain listeners.
func (m *Manager) Shutdown(ctx context.Context) {
	m.mu.Lock()
	https, plain := m.https, m.http
	m.mu.Unlock()
	if https != nil {
		_ = https.Shutdown(ctx)
	}
	if plain != nil {
		_ = plain.Shutdown(ctx)
	}
}

// Status is what the Settings > Access screen shows.
type Status struct {
	Mode        string       `json:"mode"`
	Addr        string       `json:"addr"`
	URLs        []string     `json:"urls"`
	PublicIPs   []string     `json:"public_ips"`
	Fingerprint string       `json:"fingerprint,omitempty"`
	Domain      DomainStatus `json:"domain"`
}

// DomainStatus describes the custom domain.
type DomainStatus struct {
	Name     string `json:"name"`
	State    string `json:"state"`
	Error    string `json:"error,omitempty"`
	Warning  string `json:"warning,omitempty"`
	NotAfter string `json:"not_after,omitempty"`
	URL      string `json:"url,omitempty"`
}

// Status reports the current access setup.
func (m *Manager) Status() Status {
	m.mu.Lock()
	defer m.mu.Unlock()
	st := Status{Mode: m.mode, Addr: m.opt.Addr, PublicIPs: PublicIPs(), Fingerprint: m.Fingerprint()}
	if st.PublicIPs == nil {
		st.PublicIPs = []string{}
	}
	st.URLs = MainURLs(m.opt.Addr, m.mode)
	st.Domain = DomainStatus{Name: m.domain, State: m.state, Error: m.errMsg, Warning: m.httpErr}
	if !m.notAfter.IsZero() {
		st.Domain.NotAfter = m.notAfter.UTC().Format(time.RFC3339)
	}
	if m.domain != "" {
		st.Domain.URL = "https://" + m.domain
		if m.opt.HTTPSPort != 443 {
			st.Domain.URL += ":" + strconv.Itoa(m.opt.HTTPSPort)
		}
	}
	return st
}

// MainURLs lists the addresses people can type to reach FERRY_ADDR.
func MainURLs(addr, mode string) []string {
	host, port, err := net.SplitHostPort(addr)
	if err != nil {
		return []string{}
	}
	scheme := "https"
	if mode == ModeOff {
		scheme = "http"
	}
	var hosts []string
	if host == "" || host == "0.0.0.0" || host == "::" {
		hosts = PublicIPs()
		if len(hosts) == 0 {
			hosts = LocalIPs()
		}
	} else {
		hosts = []string{host}
	}
	out := []string{}
	for _, h := range hosts {
		out = append(out, scheme+"://"+net.JoinHostPort(h, port))
	}
	return out
}

// LocalIPs lists the machine's non-loopback unicast addresses.
func LocalIPs() []string {
	var out []string
	addrs, err := net.InterfaceAddrs()
	if err != nil {
		return nil
	}
	for _, a := range addrs {
		ipn, ok := a.(*net.IPNet)
		if !ok || ipn.IP.IsLoopback() || ipn.IP.IsLinkLocalUnicast() || ipn.IP.IsMulticast() {
			continue
		}
		out = append(out, ipn.IP.String())
	}
	return out
}

var cgnat = &net.IPNet{IP: net.IPv4(100, 64, 0, 0), Mask: net.CIDRMask(10, 32)}

// PublicIPs lists addresses reachable from the internet: not private,
// not loopback/link-local, and not carrier-grade NAT (which is also where
// Tailscale addresses live).
func PublicIPs() []string {
	var v4, v6 []string
	for _, s := range LocalIPs() {
		ip := net.ParseIP(s)
		if ip == nil || ip.IsPrivate() || cgnat.Contains(ip) {
			continue
		}
		if ip.To4() != nil {
			v4 = append(v4, s)
		} else {
			v6 = append(v6, s)
		}
	}
	return append(v4, v6...)
}

// listenPublic binds port on all interfaces. If that collides with a
// program bound to one specific address (Tailscale often holds :443 on
// its own IP), it binds each public address separately instead.
func listenPublic(port int) (net.Listener, error) {
	ln, err := net.Listen("tcp", ":"+strconv.Itoa(port))
	if err == nil || !errors.Is(err, syscall.EADDRINUSE) {
		return ln, err
	}
	var lns []net.Listener
	for _, ip := range PublicIPs() {
		l, e := net.Listen("tcp", net.JoinHostPort(ip, strconv.Itoa(port)))
		if e != nil {
			for _, x := range lns {
				x.Close()
			}
			return nil, e
		}
		lns = append(lns, l)
	}
	if len(lns) == 0 {
		return nil, err
	}
	return newFanIn(lns), nil
}

func portMessage(port int, err error) string {
	if errors.Is(err, syscall.EADDRINUSE) {
		return fmt.Sprintf("Port %d is already used by another program on this server (often nginx, Apache or Caddy). Stop it, or put Ferry behind that program instead (see docs/REVERSE_PROXY.md).", port)
	}
	if errors.Is(err, syscall.EACCES) || errors.Is(err, os.ErrPermission) {
		return fmt.Sprintf("Ferry isn't allowed to open port %d. The systemd service from the installer grants this; if you run Ferry another way, give it CAP_NET_BIND_SERVICE.", port)
	}
	return fmt.Sprintf("Couldn't open port %d: %v", port, err)
}

func acmeMessage(err error) string {
	s := err.Error()
	low := strings.ToLower(s)
	switch {
	case strings.Contains(low, "ratelimit") || strings.Contains(low, "rate limit") || strings.Contains(low, "too many"):
		return "Let's Encrypt is rate-limiting this domain. Wait an hour and press Retry. Details: " + s
	case strings.Contains(low, "connection refused") || strings.Contains(low, "timeout") ||
		strings.Contains(low, "firewall") || strings.Contains(low, "connection reset"):
		return "Let's Encrypt couldn't reach this server on port 443 or 80. Open both ports in the server firewall (for example: sudo ufw allow 80,443/tcp) and in your hosting provider's firewall, then press Retry. Details: " + s
	case strings.Contains(low, "nxdomain") || strings.Contains(low, "no valid a records") || strings.Contains(low, "dns"):
		return "Let's Encrypt couldn't find the domain in DNS yet. Check the A record, wait a few minutes, then press Retry. Details: " + s
	}
	return "Getting a certificate failed. Details: " + s
}

// fanIn merges several listeners into one.
type fanIn struct {
	lns   []net.Listener
	conns chan net.Conn
	done  chan struct{}
	once  sync.Once
}

func newFanIn(lns []net.Listener) *fanIn {
	f := &fanIn{lns: lns, conns: make(chan net.Conn), done: make(chan struct{})}
	for _, l := range lns {
		go func(l net.Listener) {
			for {
				c, err := l.Accept()
				if err != nil {
					return
				}
				select {
				case f.conns <- c:
				case <-f.done:
					c.Close()
					return
				}
			}
		}(l)
	}
	return f
}

func (f *fanIn) Accept() (net.Conn, error) {
	select {
	case c := <-f.conns:
		return c, nil
	case <-f.done:
		return nil, net.ErrClosed
	}
}

func (f *fanIn) Close() error {
	f.once.Do(func() {
		close(f.done)
		for _, l := range f.lns {
			l.Close()
		}
	})
	return nil
}

func (f *fanIn) Addr() net.Addr { return f.lns[0].Addr() }

package access

import (
	"crypto/tls"
	"crypto/x509"
	"io"
	"net"
	"net/http"
	"strings"
	"testing"
	"time"
)

func TestNormalizeDomain(t *testing.T) {
	ok := map[string]string{
		"files.example.com":           "files.example.com",
		"  Files.Example.COM.  ":      "files.example.com",
		"https://files.example.com/":  "files.example.com",
		"http://a.b.example.org:8443": "a.b.example.org",
		"xn--bcher-kva.example":       "xn--bcher-kva.example",
		"104-239-66-92.sslip.io":      "104-239-66-92.sslip.io",
	}
	for in, want := range ok {
		got, err := NormalizeDomain(in)
		if err != nil || got != want {
			t.Errorf("NormalizeDomain(%q) = %q, %v; want %q", in, got, err, want)
		}
	}
	for _, in := range []string{"", "localhost", "104.239.66.92", "::1", "exa mple.com", "-bad.com", "a..b.com", "example.123", "foo_bar.com"} {
		if _, err := NormalizeDomain(in); err == nil {
			t.Errorf("NormalizeDomain(%q) accepted, want error", in)
		}
	}
}

func TestResolveMode(t *testing.T) {
	cases := []struct {
		setting, addr string
		files         bool
		want          string
	}{
		{"auto", "127.0.0.1:8080", false, ModeOff},
		{"auto", "localhost:8080", false, ModeOff},
		{"auto", "[::1]:8080", false, ModeOff},
		{"auto", "0.0.0.0:8080", false, ModeSelfSigned},
		{"auto", ":8080", false, ModeSelfSigned},
		{"auto", "104.239.66.92:8080", false, ModeSelfSigned},
		{"auto", "127.0.0.1:8080", true, ModeFiles},
		{"off", "0.0.0.0:8080", false, ModeOff},
		{"self-signed", "127.0.0.1:8080", false, ModeSelfSigned},
	}
	for _, c := range cases {
		if got := ResolveMode(c.setting, c.addr, c.files); got != c.want {
			t.Errorf("ResolveMode(%q,%q,%v) = %q, want %q", c.setting, c.addr, c.files, got, c.want)
		}
	}
}

func TestSelfSignedReusedAndRegenerated(t *testing.T) {
	dir := t.TempDir()
	a, err := LoadOrCreateSelfSigned(dir, []string{"127.0.0.1", "localhost"})
	if err != nil {
		t.Fatal(err)
	}
	b, err := LoadOrCreateSelfSigned(dir, []string{"127.0.0.1"})
	if err != nil {
		t.Fatal(err)
	}
	if a.Fingerprint != b.Fingerprint {
		t.Fatal("certificate was regenerated although it still covers the names")
	}
	c, err := LoadOrCreateSelfSigned(dir, []string{"127.0.0.1", "203.0.113.7"})
	if err != nil {
		t.Fatal(err)
	}
	if c.Fingerprint == a.Fingerprint {
		t.Fatal("certificate not regenerated for a new IP")
	}
	if err := c.Cert.Leaf.VerifyHostname("203.0.113.7"); err != nil {
		t.Fatalf("new cert does not cover the new IP: %v", err)
	}
	if time.Until(c.NotAfter) < 4*365*24*time.Hour {
		t.Fatalf("validity too short: %v", c.NotAfter)
	}
	if len(strings.Split(c.Fingerprint, ":")) != 32 {
		t.Fatalf("fingerprint format: %s", c.Fingerprint)
	}
}

// One port serves TLS and redirects plain http:// to https://.
func TestSplitListenerServesTLSAndRedirectsPlain(t *testing.T) {
	ss, err := LoadOrCreateSelfSigned(t.TempDir(), []string{"127.0.0.1"})
	if err != nil {
		t.Fatal(err)
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	split := NewSplitListener(ln)
	defer split.Close()
	app := &http.Server{
		Handler:   http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { io.WriteString(w, "hello over tls") }),
		TLSConfig: &tls.Config{Certificates: []tls.Certificate{ss.Cert}},
	}
	go app.ServeTLS(split.TLS(), "", "")
	red := &http.Server{Handler: RedirectToHTTPS()}
	go red.Serve(split.Plain())
	defer app.Close()
	defer red.Close()

	addr := ln.Addr().String()
	pool := x509.NewCertPool()
	pool.AddCert(ss.Cert.Leaf)
	client := &http.Client{
		Timeout:       5 * time.Second,
		Transport:     &http.Transport{TLSClientConfig: &tls.Config{RootCAs: pool}},
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}

	resp, err := client.Get("https://" + addr + "/x")
	if err != nil {
		t.Fatalf("https: %v", err)
	}
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if string(body) != "hello over tls" {
		t.Fatalf("https body = %q", body)
	}

	resp, err = client.Get("http://" + addr + "/some/path?q=1")
	if err != nil {
		t.Fatalf("http: %v", err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusPermanentRedirect || resp.Header.Get("Location") != "https://"+addr+"/some/path?q=1" {
		t.Fatalf("plain http got %d %q", resp.StatusCode, resp.Header.Get("Location"))
	}

	// A client that connects and says nothing must not block others.
	idle, err := net.Dial("tcp", addr)
	if err != nil {
		t.Fatal(err)
	}
	defer idle.Close()
	if _, err := client.Get("https://" + addr + "/again"); err != nil {
		t.Fatalf("https after idle conn: %v", err)
	}
}

func TestMainURLs(t *testing.T) {
	if got := MainURLs("127.0.0.1:9000", ModeOff); len(got) != 1 || got[0] != "http://127.0.0.1:9000" {
		t.Fatalf("loopback: %v", got)
	}
	if got := MainURLs("203.0.113.7:9000", ModeSelfSigned); len(got) != 1 || got[0] != "https://203.0.113.7:9000" {
		t.Fatalf("explicit host: %v", got)
	}
	for _, u := range MainURLs("0.0.0.0:9000", ModeSelfSigned) {
		if !strings.HasPrefix(u, "https://") || !strings.HasSuffix(u, ":9000") {
			t.Fatalf("wildcard: %v", u)
		}
	}
}

type memSettings map[string]string

func (m memSettings) GetSetting(k string) (string, bool, error) { v, ok := m[k]; return v, ok, nil }
func (m memSettings) SetSetting(k, v string) error              { m[k] = v; return nil }
func (m memSettings) DeleteSetting(k string) error              { delete(m, k); return nil }

func TestSetDomainRejectsBadInputWithoutSaving(t *testing.T) {
	s := memSettings{}
	m, err := New(Options{DataDir: t.TempDir(), Addr: "127.0.0.1:0", TLS: "auto", Settings: s})
	if err != nil {
		t.Fatal(err)
	}
	m.Start(http.NotFoundHandler())
	err = m.SetDomain(t.Context(), "not a domain", false)
	var de *DomainError
	if err == nil || !asDomainErr(err, &de) || de.Code != "invalid" {
		t.Fatalf("got %v", err)
	}
	// .invalid never resolves (RFC 6761).
	err = m.SetDomain(t.Context(), "ferry-test.invalid", true)
	if err == nil || !asDomainErr(err, &de) || de.Code != "dns_missing" {
		t.Fatalf("got %v", err)
	}
	if len(s) != 0 {
		t.Fatalf("settings written on failure: %v", s)
	}
	if st := m.Status(); st.Domain.Name != "" {
		t.Fatalf("status shows a domain: %+v", st.Domain)
	}
}

func asDomainErr(err error, target **DomainError) bool {
	de, ok := err.(*DomainError)
	if ok {
		*target = de
	}
	return ok
}

package access

import (
	"bufio"
	"errors"
	"net"
	"net/http"
	"sync"
	"time"
)

// SplitListener accepts connections on one port and sorts them by their
// first byte: TLS handshakes (0x16) go to TLS(), everything else (plain
// HTTP typed as http://) goes to Plain(), where a redirect server sends
// the browser to https://. This lets one port serve both without the
// "client sent an HTTP request to an HTTPS server" error page.
type SplitListener struct {
	inner   net.Listener
	tlsCh   chan net.Conn
	plainCh chan net.Conn
	done    chan struct{}
	once    sync.Once
}

// NewSplitListener starts sorting connections from inner.
func NewSplitListener(inner net.Listener) *SplitListener {
	s := &SplitListener{
		inner:   inner,
		tlsCh:   make(chan net.Conn),
		plainCh: make(chan net.Conn),
		done:    make(chan struct{}),
	}
	go s.loop()
	return s
}

func (s *SplitListener) loop() {
	for {
		c, err := s.inner.Accept()
		if err != nil {
			var ne net.Error
			if errors.As(err, &ne) && ne.Timeout() {
				time.Sleep(50 * time.Millisecond)
				continue
			}
			s.Close()
			return
		}
		go s.sort(c)
	}
}

func (s *SplitListener) sort(c net.Conn) {
	// A client that connects and never speaks must not hold a goroutine
	// forever.
	_ = c.SetReadDeadline(time.Now().Add(10 * time.Second))
	br := bufio.NewReader(c)
	first, err := br.Peek(1)
	if err != nil {
		c.Close()
		return
	}
	_ = c.SetReadDeadline(time.Time{})
	pc := &peekedConn{Conn: c, r: br}
	ch := s.plainCh
	if first[0] == 0x16 {
		ch = s.tlsCh
	}
	select {
	case ch <- pc:
	case <-s.done:
		c.Close()
	}
}

// Close stops accepting on the underlying listener.
func (s *SplitListener) Close() error {
	var err error
	s.once.Do(func() {
		close(s.done)
		err = s.inner.Close()
	})
	return err
}

// TLS returns the listener carrying TLS connections.
func (s *SplitListener) TLS() net.Listener { return &subListener{s: s, ch: s.tlsCh} }

// Plain returns the listener carrying plain-text connections.
func (s *SplitListener) Plain() net.Listener { return &subListener{s: s, ch: s.plainCh} }

type subListener struct {
	s  *SplitListener
	ch chan net.Conn
}

func (l *subListener) Accept() (net.Conn, error) {
	select {
	case c := <-l.ch:
		return c, nil
	case <-l.s.done:
		return nil, net.ErrClosed
	}
}
func (l *subListener) Close() error   { return l.s.Close() }
func (l *subListener) Addr() net.Addr { return l.s.inner.Addr() }

type peekedConn struct {
	net.Conn
	r *bufio.Reader
}

func (c *peekedConn) Read(p []byte) (int, error) { return c.r.Read(p) }

// RedirectToHTTPS answers every plain-HTTP request with a permanent
// redirect to the same host and path over https.
func RedirectToHTTPS() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Host == "" {
			http.Error(w, "use https://", http.StatusBadRequest)
			return
		}
		http.Redirect(w, r, "https://"+r.Host+r.URL.RequestURI(), http.StatusPermanentRedirect)
	})
}

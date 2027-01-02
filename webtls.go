package main

// HTTPS for the web UI, built in.
//
// One port answers both: the first byte of a connection tells TLS from plain
// HTTP. With HTTPS on, a page asked for over http:// is sent to https://, an
// API call that would carry a password or a session is refused, and the calls
// machines make with a token of their own go on working (plainHTTPAllowed).
//
// HTTPS is off until somebody turns it on, in Settings -> HTTPS or with
// --tls; a new installation and an old one alike start on plain HTTP. The
// choice and the certificate live in the data directory:
//
//	https.json      the choice, and the names the certificate is to carry
//	https-self.pem  the self-signed certificate and its key
//	https-own.pem   the certificate and key put in through the web UI

import (
	"bufio"
	"bytes"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/base32"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"io/fs"
	"log"
	"math/big"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"
)

const (
	tlsOff  = "off"
	tlsSelf = "self"
	tlsOwn  = "own"

	tlsFileName     = "https.json"
	tlsSelfFileName = "https-self.pem"
	tlsOwnFileName  = "https-own.pem"

	selfCertLife = 365 * 24 * time.Hour
	certSoon     = 30 * 24 * time.Hour // a self-signed certificate is renewed, any other reported, this long before its end
	certRetry    = time.Minute         // between attempts at a renewal that failed
	maxCertNames = 32

	// tlsSessionCookie is the session cookie over built-in HTTPS. It needs a
	// name of its own: a browser does not let a plain HTTP answer replace a
	// Secure cookie, so after a return to plain HTTP the old one would stand
	// in the way of every new login.
	sessionCookie    = "curveping_session"
	tlsSessionCookie = "__Host-curveping_session"
)

// tlsFlags are the start options about HTTPS.
type tlsFlags struct {
	http, tls bool
	cert, key string
}

// tlsPlan is what the start options and the data directory decide, before
// anything is written: --check reports on it, openWebTLS carries it out.
type tlsPlan struct {
	mode      string
	lock      string // the start option that decides; "" leaves it to Settings -> HTTPS
	cert, key string // --tls-cert and --tls-key
	names     []string
	hosts     []string // --allow-host names: the certificate carries them too
	problem   string   // the saved choice cannot be read
}

// savedTLS is https.json.
type savedTLS struct {
	Mode  string   `json:"mode"`
	Names []string `json:"names,omitempty"`
}

// planTLS decides how the web UI is served. Flags win over the environment,
// both over the saved choice. local is the option that keeps the port on this
// machine, --localhost or a loopback --listen, "" for none: then a proxy here
// does HTTPS, so the port stays plain HTTP unless a flag says otherwise.
func planTLS(dir string, f tlsFlags, local string, getenv func(string) string) (tlsPlan, error) {
	named := [3]string{"--tls-cert", "--tls", "--http"}
	if f == (tlsFlags{}) {
		for _, name := range []string{"CURVEPING_HTTP", "CURVEPING_TLS"} {
			if v := getenv(name); v != "" && v != "1" && v != "0" {
				log.Printf("WARNING: %s=%q is ignored: give 1 to turn it on, or leave it unset", name, v)
			}
		}
		f = tlsFlags{http: getenv("CURVEPING_HTTP") == "1", tls: getenv("CURVEPING_TLS") == "1",
			cert: getenv("CURVEPING_TLS_CERT"), key: getenv("CURVEPING_TLS_KEY")}
		named = [3]string{"CURVEPING_TLS_CERT", "CURVEPING_TLS", "CURVEPING_HTTP"}
	} else if getenv("CURVEPING_HTTP") != "" || getenv("CURVEPING_TLS") != "" ||
		getenv("CURVEPING_TLS_CERT") != "" || getenv("CURVEPING_TLS_KEY") != "" {
		log.Printf("WARNING: HTTPS start options are given, so CURVEPING_HTTP, CURVEPING_TLS, CURVEPING_TLS_CERT and CURVEPING_TLS_KEY are ignored")
	}
	p := tlsPlan{mode: tlsOff, cert: f.cert, key: f.key}
	saved, err := readSavedTLS(dir)
	switch {
	case err == nil:
		p.mode, p.names = saved.Mode, saved.Names
	case !errors.Is(err, fs.ErrNotExist):
		// Somebody chose something here; never guess that it was plain HTTP.
		p.mode, p.problem = tlsSelf, err.Error()
	}
	switch {
	case f.http && (f.tls || f.cert != "" || f.key != ""):
		return p, errors.New("--http cannot be combined with --tls, --tls-cert or --tls-key: choose plain HTTP or HTTPS")
	case (f.cert == "") != (f.key == ""):
		return p, errors.New("--tls-cert and --tls-key belong together: give the certificate file and its key file")
	case f.cert != "":
		p.mode, p.lock = tlsOwn, named[0]
		if _, err := loadCertFiles(f.cert, f.key); err != nil {
			return p, fmt.Errorf("--tls-cert/--tls-key: %w", err)
		}
	case f.tls:
		p.mode, p.lock = tlsSelf, named[1]
	case f.http:
		p.mode, p.lock = tlsOff, named[2]
	case local != "":
		p.mode, p.lock = tlsOff, local
	}
	return p, nil
}

func readSavedTLS(dir string) (savedTLS, error) {
	var s savedTLS
	b, err := os.ReadFile(filepath.Join(dir, tlsFileName))
	if err != nil {
		return s, err
	}
	if err := json.Unmarshal(b, &s); err != nil || (s.Mode != tlsOff && s.Mode != tlsSelf && s.Mode != tlsOwn) {
		return s, fmt.Errorf("%s is damaged; choose again under Settings, HTTPS", tlsFileName)
	}
	return s, nil
}

// webTLS is the web UI's HTTPS state. A change applies to the next
// connection; nothing restarts.
type webTLS struct {
	dir   string
	lock  string
	hosts []string

	mu      sync.RWMutex
	mode    string
	names   []string
	cert    *tls.Certificate // what the handshake serves; nil when off
	problem string           // why HTTPS is not as chosen
	retry   time.Time        // no new attempt at a failed renewal before this
}

// openWebTLS carries out a plan. A chosen certificate that cannot be used is
// replaced by the self-signed one, with a warning: the page stays reachable
// and never falls back to plain HTTP by itself.
func openWebTLS(dir string, p tlsPlan) (*webTLS, error) {
	t := &webTLS{dir: dir, lock: p.lock, hosts: p.hosts, mode: p.mode, names: p.names, problem: p.problem}
	if t.mode == tlsOwn {
		var c *tls.Certificate
		var err error
		if p.cert != "" {
			if c, err = loadCertFiles(p.cert, p.key); err != nil {
				return nil, fmt.Errorf("--tls-cert/--tls-key: %w", err)
			}
			if err := certDates(c.Leaf, time.Now()); err != nil {
				// Probing matters more than the page: start, and say so.
				t.problem = err.Error() + "; it is served all the same and browsers warn: replace the file and restart"
			}
		} else if c, err = loadSavedCert(dir); err != nil {
			t.mode, t.problem = tlsSelf, "your own certificate cannot be used, a self-signed one is served instead: "+err.Error()
		}
		t.cert = c
		if c != nil && t.problem == "" && time.Until(c.Leaf.NotAfter) <= certSoon {
			t.problem = "your own certificate expires on " + c.Leaf.NotAfter.Format(time.DateOnly) + "; put in a new one before then"
		}
	}
	if t.mode == tlsSelf {
		c, err := t.selfSigned(t.names, time.Now())
		if err != nil {
			return nil, fmt.Errorf("self-signed certificate: %w", err)
		}
		t.cert = c
	}
	if t.problem != "" {
		log.Printf("WARNING: HTTPS: %s", t.problem)
	}
	return t, nil
}

func (t *webTLS) save(mode string, names []string) error {
	b, err := json.MarshalIndent(savedTLS{Mode: mode, Names: names}, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(t.dir, 0o700); err != nil {
		return err
	}
	return writeFileAtomic(filepath.Join(t.dir, tlsFileName), append(b, '\n'), 0o600)
}

// on reports whether the page is served over HTTPS. A nil webTLS is plain HTTP.
func (t *webTLS) on() bool {
	if t == nil {
		return false
	}
	t.mu.RLock()
	defer t.mu.RUnlock()
	return t.mode != tlsOff
}

func (t *webTLS) scheme() string {
	if t.on() {
		return "https"
	}
	return "http"
}

// ---- the certificate -----------------------------------------------------------------

// selfSigned returns the self-signed certificate in the data directory, made
// or renewed when it has to be. A renewal keeps the key, because cluster
// followers recognise their leader by it (joinPin).
func (t *webTLS) selfSigned(names []string, now time.Time) (*tls.Certificate, error) {
	path := filepath.Join(t.dir, tlsSelfFileName)
	want := append(slices.Clone(names), t.hosts...)
	var key *ecdsa.PrivateKey
	if c, err := tls.LoadX509KeyPair(path, path); err == nil {
		if !now.Before(c.Leaf.NotBefore) && c.Leaf.NotAfter.Sub(now) > certSoon && certHas(c.Leaf, want) {
			return &c, nil
		}
		key, _ = c.PrivateKey.(*ecdsa.PrivateKey)
	}
	if key == nil {
		k, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
		if err != nil {
			return nil, err
		}
		key = k
	}
	b, err := makeSelfSigned(key, want, now)
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(t.dir, 0o700); err != nil {
		return nil, err
	}
	if err := writeFileAtomic(path, b, 0o600); err != nil {
		return nil, err
	}
	c, err := tls.X509KeyPair(b, b)
	return &c, err
}

func makeSelfSigned(key *ecdsa.PrivateKey, names []string, now time.Time) ([]byte, error) {
	serial, err := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 127))
	if err != nil {
		return nil, err
	}
	tpl := &x509.Certificate{
		SerialNumber:          serial,
		Subject:               pkix.Name{CommonName: "curveping", Organization: []string{"curveping self-signed"}},
		NotBefore:             now.Add(-time.Hour),
		NotAfter:              now.Add(selfCertLife),
		KeyUsage:              x509.KeyUsageDigitalSignature,
		ExtKeyUsage:           []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		BasicConstraintsValid: true,
		DNSNames:              []string{"localhost"},
		IPAddresses:           []net.IP{net.IPv4(127, 0, 0, 1), net.IPv6loopback},
	}
	if h, err := os.Hostname(); err == nil {
		names = append([]string{h}, names...)
	}
	for _, n := range names {
		if ip := net.ParseIP(n); ip != nil {
			if !slices.ContainsFunc(tpl.IPAddresses, ip.Equal) {
				tpl.IPAddresses = append(tpl.IPAddresses, ip)
			}
		} else if n = normalHostName(n); n != "" && !slices.Contains(tpl.DNSNames, n) {
			tpl.DNSNames = append(tpl.DNSNames, n)
		}
	}
	der, err := x509.CreateCertificate(rand.Reader, tpl, tpl, &key.PublicKey, key)
	if err != nil {
		return nil, err
	}
	kb, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		return nil, err
	}
	return append(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}),
		pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: kb})...), nil
}

// certHas reports whether the certificate carries every one of names.
func certHas(c *x509.Certificate, names []string) bool {
	for _, n := range names {
		if ip := net.ParseIP(n); ip != nil {
			if !slices.ContainsFunc(c.IPAddresses, ip.Equal) {
				return false
			}
		} else if !slices.Contains(c.DNSNames, normalHostName(n)) {
			return false
		}
	}
	return true
}

// loadSavedCert reads the certificate put in through the web UI. One outside
// its dates is an error: a self-signed one takes its place.
func loadSavedCert(dir string) (*tls.Certificate, error) {
	path := filepath.Join(dir, tlsOwnFileName)
	c, err := loadCertFiles(path, path)
	if err == nil {
		err = certDates(c.Leaf, time.Now())
	}
	if err != nil {
		return nil, err
	}
	return c, nil
}

// loadCertFiles reads a certificate (chain) and its key from PEM files; both
// may be the same file. The dates are the caller's to check.
func loadCertFiles(certFile, keyFile string) (*tls.Certificate, error) {
	certPEM, err := os.ReadFile(certFile)
	if err != nil {
		return nil, err
	}
	keyPEM, err := os.ReadFile(keyFile)
	if err != nil {
		return nil, err
	}
	return readCert(certPEM, keyPEM)
}

// parseCert is readCert for a certificate that has to be valid now.
func parseCert(certPEM, keyPEM []byte) (*tls.Certificate, error) {
	c, err := readCert(certPEM, keyPEM)
	if err == nil {
		err = certDates(c.Leaf, time.Now())
	}
	if err != nil {
		return nil, err
	}
	return c, nil
}

func readCert(certPEM, keyPEM []byte) (*tls.Certificate, error) {
	c, err := tls.X509KeyPair(certPEM, keyPEM)
	if err != nil {
		return nil, fmt.Errorf("not a PEM certificate with its own private key: %w", err)
	}
	if k, ok := c.Leaf.PublicKey.(*rsa.PublicKey); ok && k.N.BitLen() < 2048 {
		return nil, fmt.Errorf("the RSA key has only %d bits; browsers want 2048 or more", k.N.BitLen())
	}
	return &c, nil
}

func certDates(c *x509.Certificate, now time.Time) error {
	if now.Before(c.NotBefore) {
		return fmt.Errorf("the certificate is not valid before %s", c.NotBefore.Format(time.DateOnly))
	}
	if now.After(c.NotAfter) {
		return fmt.Errorf("the certificate expired on %s", c.NotAfter.Format(time.DateOnly))
	}
	return nil
}

// certificate is the handshake's source. A self-signed certificate close to
// its end is renewed here, so a process that runs for years needs no restart.
func (t *webTLS) certificate(*tls.ClientHelloInfo) (*tls.Certificate, error) {
	now := time.Now()
	t.mu.RLock()
	mode, c, retry := t.mode, t.cert, t.retry
	t.mu.RUnlock()
	if c == nil {
		return nil, errors.New("HTTPS is off")
	}
	if mode != tlsSelf || (!now.Before(c.Leaf.NotBefore) && c.Leaf.NotAfter.Sub(now) > certSoon) || now.Before(retry) {
		return c, nil
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.mode != tlsSelf || t.cert != c || now.Before(t.retry) { // changed, or renewed by another handshake
		if t.cert == nil {
			return nil, errors.New("HTTPS is off")
		}
		return t.cert, nil
	}
	fresh, err := t.selfSigned(t.names, now)
	if err != nil {
		t.problem, t.retry = "the self-signed certificate could not be renewed: "+err.Error(), now.Add(certRetry)
		log.Printf("WARNING: HTTPS: %s", t.problem)
		return c, nil
	}
	t.cert, t.problem = fresh, ""
	log.Printf("HTTPS: renewed the self-signed certificate, valid until %s; fingerprint %s",
		fresh.Leaf.NotAfter.Format(time.DateOnly), fingerprint(fresh.Leaf))
	return fresh, nil
}

func (t *webTLS) leaf() *x509.Certificate {
	if t == nil {
		return nil
	}
	t.mu.RLock()
	defer t.mu.RUnlock()
	if t.cert == nil {
		return nil
	}
	return t.cert.Leaf
}

// fingerprint is the SHA-256 of a certificate as browsers show it.
func fingerprint(c *x509.Certificate) string {
	sum := sha256.Sum256(c.Raw)
	return strings.ReplaceAll(fmt.Sprintf("% X", sum[:]), " ", ":")
}

// ---- cluster: how a follower recognises a self-signed leader -----------------------

// keyPin identifies a certificate's public key: 128 bits of its SHA-256, in
// the letters a join code is written in.
func keyPin(c *x509.Certificate) string {
	sum := sha256.Sum256(c.RawSubjectPublicKeyInfo)
	return strings.ToLower(base32.StdEncoding.WithPadding(base32.NoPadding).EncodeToString(sum[:16]))
}

// joinPin is what a self-signed leader adds to a join code, "-" and its key
// pin: nobody vouches for such a certificate, so the code does. Other
// certificates are checked the usual way and add nothing.
func (t *webTLS) joinPin() string {
	if t == nil {
		return ""
	}
	t.mu.RLock()
	defer t.mu.RUnlock()
	if t.mode != tlsSelf || t.cert == nil {
		return ""
	}
	return "-" + keyPin(t.cert.Leaf)
}

// splitJoinCode separates a join code from the leader's key pin, if it has one.
func splitJoinCode(s string) (code, pin string) {
	code, pin, _ = strings.Cut(strings.ToLower(strings.TrimSpace(s)), "-")
	return code, pin
}

// leaderTLS is how a follower checks its leader's certificate: nil, the usual
// check, without a pin. With one, the key must be the pinned one, or the
// certificate must pass the usual check (the leader has got a real one since).
func leaderTLS(leader, pin string) *tls.Config {
	if pin == "" {
		return nil
	}
	host := ""
	if u, err := url.Parse(strings.TrimSpace(leader)); err == nil {
		host = u.Hostname()
	}
	return &tls.Config{
		MinVersion:         tls.VersionTLS12,
		InsecureSkipVerify: true, // VerifyConnection decides instead
		VerifyConnection: func(cs tls.ConnectionState) error {
			leaf := cs.PeerCertificates[0]
			if keyPin(leaf) == pin {
				return nil
			}
			if host == "" { // an empty name would skip the name check
				return errors.New("the leader's address has no host name")
			}
			opts := x509.VerifyOptions{DNSName: host, Intermediates: x509.NewCertPool()}
			for _, c := range cs.PeerCertificates[1:] {
				opts.Intermediates.AddCert(c)
			}
			if _, err := leaf.Verify(opts); err != nil {
				return fmt.Errorf("its certificate is not the one the join code named (%w); if the leader was set up anew, leave the cluster and join again", err)
			}
			return nil
		},
	}
}

// ---- one port for both -----------------------------------------------------------------

// serveWeb runs the web server until it is shut down.
func serveWeb(srv *http.Server, t *webTLS) error {
	ln, err := net.Listen("tcp", srv.Addr)
	if err != nil {
		return err
	}
	if t == nil {
		return srv.Serve(ln)
	}
	srv.TLSConfig = &tls.Config{MinVersion: tls.VersionTLS12, NextProtos: []string{"h2", "http/1.1"}, GetCertificate: t.certificate}
	srv.ErrorLog = log.New(webErrors{}, "", 0)
	return srv.Serve(newDualListener(ln, t, srv.TLSConfig, srv.ReadHeaderTimeout))
}

// webErrors passes the web server's own messages on to the log, without the
// failed handshakes: a browser makes one each time it meets a self-signed
// certificate, and so does every port scan.
type webErrors struct{}

func (webErrors) Write(b []byte) (int, error) {
	if !bytes.HasPrefix(b, []byte("http: TLS handshake error")) {
		log.Print(string(b))
	}
	return len(b), nil
}

// dualListener gives http.Server TLS connections and plain ones from one port.
type dualListener struct {
	net.Listener
	t     *webTLS
	conf  *tls.Config
	wait  time.Duration // for a connection's first byte
	conns chan net.Conn
	errs  chan error
	done  chan struct{}
	once  sync.Once
}

func newDualListener(ln net.Listener, t *webTLS, conf *tls.Config, wait time.Duration) *dualListener {
	l := &dualListener{Listener: ln, t: t, conf: conf, wait: wait,
		conns: make(chan net.Conn), errs: make(chan error), done: make(chan struct{})}
	go l.run()
	return l
}

func (l *dualListener) run() {
	for {
		c, err := l.Listener.Accept()
		if err == nil {
			go l.sort(c)
			continue
		}
		select {
		case l.errs <- err: // http.Server waits after a passing error, then asks again
		case <-l.done:
			return
		}
	}
}

// sort looks at a connection's first byte, in a goroutine of its own so that
// a silent client keeps nobody waiting. With HTTPS off it does not look.
func (l *dualListener) sort(c net.Conn) {
	out := c
	if l.t.on() {
		c.SetReadDeadline(time.Now().Add(l.wait))
		br := bufio.NewReader(c)
		b, err := br.Peek(1)
		if err != nil {
			c.Close()
			return
		}
		c.SetReadDeadline(time.Time{})
		out = &peekedConn{Conn: c, r: br}
		if b[0] == 0x16 { // a TLS handshake record
			out = tls.Server(out, l.conf)
		}
	}
	select {
	case l.conns <- out:
	case <-l.done:
		c.Close()
	}
}

func (l *dualListener) Accept() (net.Conn, error) {
	select {
	case c := <-l.conns:
		return c, nil
	case err := <-l.errs:
		return nil, err
	case <-l.done:
		return nil, net.ErrClosed
	}
}

func (l *dualListener) Close() error {
	l.once.Do(func() { close(l.done) })
	return l.Listener.Close()
}

// peekedConn reads what was looked at before the rest.
type peekedConn struct {
	net.Conn
	r *bufio.Reader
}

func (p *peekedConn) Read(b []byte) (int, error) { return p.r.Read(b) }

// ---- what plain HTTP still gets ------------------------------------------------------

// plainHTTPAllowed are the calls answered over plain HTTP while HTTPS is on.
// Each brings its own token or code, or needs none: a Zabbix host, a follower
// and a container's health check set up with an http:// address go on working.
func plainHTTPAllowed(r *http.Request) bool {
	switch r.URL.Path {
	case "/api/version", "/api/stats", "/api/cluster/join", "/api/cluster/config", "/api/cluster/report":
		return true
	}
	return false
}

// gate sends plain HTTP to HTTPS while HTTPS is on. A --trusted-proxy that
// says the browser came over HTTPS is let through: sending it on would only
// loop. The same header from anyone else is ignored (viaTLS).
func (t *webTLS) gate(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.TLS != nil && t.hsts() {
			w.Header().Set("Strict-Transport-Security", hstsValue)
		}
		if viaTLS(r) || !t.on() || plainHTTPAllowed(r) {
			next.ServeHTTP(w, r)
			return
		}
		if r.Host == "" {
			jsonErr(w, http.StatusBadRequest, "this curveping is served over HTTPS")
			return
		}
		host := r.Host
		if p := strings.LastIndexByte(host, ':'); p < 0 || strings.HasSuffix(host, "]") {
			host += ":80" // what the browser left out; the port stays the same
		}
		to := "https://" + host + r.URL.RequestURI()
		w.Header().Set("Cache-Control", "no-store") // HTTPS can be turned off again
		if strings.HasPrefix(r.URL.Path, "/api/") {
			// Not a redirect: a client that follows one never notices that it
			// sends its password unencrypted first.
			w.Header().Set("Location", to)
			jsonErr(w, http.StatusUpgradeRequired, "this curveping is served over HTTPS: use "+to)
			return
		}
		http.Redirect(w, r, to, http.StatusTemporaryRedirect)
	})
}

// hsts tells browsers to insist on HTTPS, for a certificate of one's own only:
// with a self-signed one they would also refuse to let anybody past the warning.
func (t *webTLS) hsts() bool {
	if t == nil {
		return false
	}
	t.mu.RLock()
	defer t.mu.RUnlock()
	return t.mode == tlsOwn && t.cert != nil && !bytes.Equal(t.cert.Leaf.RawIssuer, t.cert.Leaf.RawSubject)
}

// sessionCookieName is the session cookie's name for this request.
func sessionCookieName(r *http.Request) string {
	if r.TLS != nil {
		return tlsSessionCookie
	}
	return sessionCookie
}

// ---- Settings -> HTTPS -----------------------------------------------------------------

// tlsStatus is the answer of GET /api/https.
type tlsStatus struct {
	Mode     string    `json:"mode"`                // off, self or own
	LockedBy string    `json:"locked_by,omitempty"` // the start option that decides
	Names    []string  `json:"names"`               // extra names asked for
	Cert     *certInfo `json:"cert,omitempty"`      // what the handshake serves
	Problem  string    `json:"problem,omitempty"`   // why it is not as chosen
}

type certInfo struct {
	Names       []string `json:"names"`
	Expires     int64    `json:"expires"` // unix seconds
	Fingerprint string   `json:"fingerprint"`
}

func (t *webTLS) status() tlsStatus {
	s := tlsStatus{Mode: tlsOff, Names: []string{}}
	if t == nil {
		return s
	}
	t.mu.RLock()
	defer t.mu.RUnlock()
	s.Mode, s.LockedBy, s.Problem = t.mode, t.lock, t.problem
	s.Names = append(s.Names, t.names...)
	if t.cert != nil {
		c := t.cert.Leaf
		i := &certInfo{Names: append([]string{}, c.DNSNames...), Expires: c.NotAfter.Unix(), Fingerprint: fingerprint(c)}
		for _, ip := range c.IPAddresses {
			i.Names = append(i.Names, ip.String())
		}
		s.Cert = i
	}
	return s
}

// tlsChange is the body of PUT /api/https.
type tlsChange struct {
	Mode  string   `json:"mode"`
	Names []string `json:"names"`    // self: more names and addresses for the certificate
	Cert  string   `json:"cert_pem"` // own: the certificate, followed by its chain
	Key   string   `json:"key_pem"`  // own: its private key
}

var (
	errTLSLocked = errors.New("HTTPS is set by a start option")
	errTLSSave   = errors.New("saving the HTTPS settings")
)

// change applies a choice made in the web UI. Nothing changes unless all of
// it can be done; the next connection is served the new way.
func (t *webTLS) change(c tlsChange, now time.Time) error {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.lock != "" {
		return fmt.Errorf("%w (%s): remove it and restart to choose here", errTLSLocked, t.lock)
	}
	var cert *tls.Certificate
	var names []string
	var err error
	own := filepath.Join(t.dir, tlsOwnFileName)
	switch c.Mode {
	case tlsOff:
	case tlsSelf:
		if names, err = certNames(c.Names); err != nil {
			return err
		}
		if cert, err = t.selfSigned(names, now); err != nil {
			return fmt.Errorf("%w: self-signed certificate: %w", errTLSSave, err)
		}
	case tlsOwn:
		if cert, err = parseCert([]byte(c.Cert), []byte(c.Key)); err != nil {
			return err
		}
		if err := writeFileAtomic(own, []byte(strings.TrimSpace(c.Cert)+"\n"+strings.TrimSpace(c.Key)+"\n"), 0o600); err != nil {
			return fmt.Errorf("%w: %w", errTLSSave, err)
		}
	default:
		return fmt.Errorf("mode must be %q, %q or %q", tlsOff, tlsSelf, tlsOwn)
	}
	if err := t.save(c.Mode, names); err != nil {
		return fmt.Errorf("%w: %w", errTLSSave, err)
	}
	if c.Mode != tlsOwn {
		// A private key nothing uses any more has no business lying around.
		if err := os.Remove(own); err != nil && !errors.Is(err, fs.ErrNotExist) {
			log.Printf("WARNING: HTTPS: could not remove %s: %v", own, err)
		}
	}
	t.mode, t.names, t.cert, t.problem, t.retry = c.Mode, names, cert, "", time.Time{}
	if c.Mode == tlsOwn && cert.Leaf.NotAfter.Sub(now) <= certSoon {
		t.problem = "your own certificate expires on " + cert.Leaf.NotAfter.Format(time.DateOnly) + "; put in a new one before then"
	}
	return nil
}

// certNames checks the names and addresses asked for in the web UI.
func certNames(in []string) ([]string, error) {
	var out []string
	for _, n := range in {
		n = strings.TrimSpace(n)
		if n == "" {
			continue
		}
		if ip := net.ParseIP(strings.Trim(n, "[]")); ip != nil {
			n = ip.String()
		} else if h := normalHostName(n); h != "" && !numericButNotIP(h) {
			n = h
		} else {
			return nil, fmt.Errorf("%q is not a host name or an IP address (no port, no https://)", n)
		}
		if !slices.Contains(out, n) {
			out = append(out, n)
		}
	}
	if len(out) > maxCertNames {
		return nil, fmt.Errorf("%d names, at most %d", len(out), maxCertNames)
	}
	return out, nil
}

func (a *webApp) registerHTTPS(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/https", a.guard(func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, a.cfg.TLS.status())
	}))
	mux.HandleFunc("PUT /api/https", a.write(a.putHTTPS))
	// The certificate alone, to add to the trusted ones of a device. It is
	// public: every handshake shows it.
	mux.HandleFunc("GET /api/https/cert", a.guard(func(w http.ResponseWriter, r *http.Request) {
		c := a.cfg.TLS.leaf()
		if c == nil {
			jsonErr(w, http.StatusNotFound, "HTTPS is off: there is no certificate")
			return
		}
		w.Header().Set("Content-Type", "application/x-pem-file")
		w.Header().Set("Content-Disposition", `attachment; filename="curveping.crt"`)
		pem.Encode(w, &pem.Block{Type: "CERTIFICATE", Bytes: c.Raw})
	}))
}

// putHTTPS is PUT /api/https.
func (a *webApp) putHTTPS(w http.ResponseWriter, r *http.Request, _ int64) {
	var body tlsChange
	if !decodeJSONMax(w, r, &body, 128<<10) {
		return
	}
	t := a.cfg.TLS
	if t == nil {
		jsonErr(w, http.StatusConflict, errTLSLocked.Error())
		return
	}
	if body.Key != "" && !viaTLS(r) && !loopbackRemote(r) {
		jsonErr(w, http.StatusBadRequest, "a private key is not taken over plain HTTP: switch to the self-signed certificate first, then put in your own over HTTPS")
		return
	}
	had := t.hsts()
	if err := t.change(body, time.Now()); err != nil {
		switch {
		case errors.Is(err, errTLSLocked):
			jsonErr(w, http.StatusConflict, err.Error())
		case errors.Is(err, errTLSSave):
			internalErr(w, err)
		default:
			jsonErr(w, http.StatusBadRequest, err.Error())
		}
		return
	}
	if had && !t.hsts() && r.TLS != nil {
		w.Header().Set("Strict-Transport-Security", "max-age=0") // or this browser would insist on HTTPS for a year
	}
	log.Printf("HTTPS: %s (from the web UI)", t.describe())
	writeJSON(w, t.status())
}

// describe is the state in a few words, for the log and the security summary.
func (t *webTLS) describe() string {
	c := t.leaf()
	if !t.on() || c == nil {
		return "off, plain HTTP"
	}
	s := t.status()
	what := "self-signed certificate"
	if s.Mode == tlsOwn {
		what = "your own certificate"
	}
	return fmt.Sprintf("on, %s, valid until %s", what, c.NotAfter.Format(time.DateOnly))
}

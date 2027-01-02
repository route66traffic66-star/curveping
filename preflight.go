package main

// Start-up made easy to get right, without loosening anything.
//
// Three tools, each for a moment where an operator can go wrong:
//
//   - prepare reads every flag and credential and returns ALL the problems at once,
//     so a start that is refused names everything to fix, not the first thing.
//   - --check runs the same preparation plus the checks that need the machine (data
//     directory, database version, port, plugins) and reports, without starting:
//     run it before restarting a service, and a mistake never takes monitoring down.
//   - --gen-token writes a strong random token to a file only its owner can read,
//     so the safe way to configure Zabbix is also the easy one.
//
// And at every start a security summary says, in one block, what is exposed: where
// it listens, whether there is a login, whether editing is on, what integrations run.
//
// Every refusal stays a refusal. These tools only make the right configuration
// easier to reach (ISO/IEC 27001:2022 A.8.9 configuration management, A.8.15
// logging, A.8.24 use of cryptography; ISO/IEC 25010:2023 user error protection).

import (
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// setup is everything the command line and the environment decided.
type setup struct {
	cfg             *Config
	users           map[string]string
	userStore       *UserStore
	localOnly       bool
	probes          bool
	probesOffPublic bool // probers gave way to --public-only (they were only on by default)
	publicOnly      bool // probes may only reach public addresses
	cliPasswd       bool // a password was given on the command line (visible in ps)
	tokenIgnored    bool // a Zabbix token is set but --zabbix was not given
	tls             tlsPlan
}

// startFlags are the parsed flags prepare works from.
type startFlags struct {
	days                     int
	localOnly, zabbix, probe bool
	listen                   string // --listen: host, host:port or :port ("" = default)
	port                     int    // --port (default 8518)
	portSaid                 bool   // --port was given, so it can conflict with --listen
	// probeDefaulted: probers are on only because that is the default, the
	// user did not ask for them. --public-only then turns them off quietly
	// instead of refusing to start; an explicit --probes is refused.
	probeDefaulted bool
	publicOnly     bool
	tls            tlsFlags
}

// prepare turns flags, key=value arguments and the environment into a setup. It
// does not stop at the first problem: every problem is returned, so whoever reads
// the refusal can fix them all in one go.
func prepare(f startFlags, args []string, getenv func(string) string) (setup, []error) {
	var problems []error
	s := setup{cfg: defaultConfig(), localOnly: f.localOnly, probes: f.probe}
	days, err := retentionDays(f.days)
	if err != nil {
		problems = append(problems, err)
		days = defaultDays
	}
	s.cfg.RetentionDays = days

	token, rest, ignored, err := resolveZabbixToken(f.zabbix, args, getenv)
	if err != nil {
		problems = append(problems, err)
	}
	s.tokenIgnored = ignored
	s.cfg.StatsToken = token

	users, cliPasswd, err := resolveAuth(rest, getenv)
	if err != nil {
		problems = append(problems, err)
	}
	s.users, s.cliPasswd = users, cliPasswd

	if addr, local, err := resolveListen(f); err != nil {
		problems = append(problems, err)
		if f.localOnly {
			s.cfg.Listen = "127.0.0.1" + portOf(s.cfg.Listen)
		}
	} else {
		s.cfg.Listen = addr
		s.localOnly = local
	}
	s.cfg.LocalOnly = s.localOnly
	local := ""
	if f.localOnly {
		local = "--localhost"
	} else if s.localOnly {
		local = "--listen"
	}
	if s.tls, err = planTLS(s.cfg.DataDir, f.tls, local, getenv); err != nil {
		problems = append(problems, err)
		s.tls = tlsPlan{} // nothing to report on
	}
	s.publicOnly = f.publicOnly || getenv("CURVEPING_PUBLIC_ONLY") == "1"
	if s.publicOnly && s.probes {
		if f.probeDefaulted {
			s.probes = false
			s.probesOffPublic = true
		} else {
			problems = append(problems, errors.New("--public-only cannot be combined with --probes: an external prober can reach any address (drop --probes, or add --no-probes)"))
		}
	}
	us, err := openUserStore(filepath.Join(s.cfg.DataDir, "users.json"))
	if err != nil {
		problems = append(problems, fmt.Errorf("users.json: %v", err))
	} else {
		s.userStore = us
		s.cfg.Users = us
	}

	return s, problems
}

// securitySummary describes what this instance exposes. Lines that deserve a second
// look start with "!".
func securitySummary(s setup, probesLoaded []string) []string {
	var out []string
	line := func(risky bool, name, text string) {
		mark := " "
		if risky {
			mark = "!"
		}
		out = append(out, fmt.Sprintf("%s %-9s %s", mark, name, text))
	}
	if s.localOnly {
		line(false, "listen", s.cfg.Listen+" (this machine only)")
	} else {
		line(true, "listen", s.cfg.Listen+" (every interface: reachable from the network)")
	}
	switch risky, text := tlsSummary(s); {
	case text != "":
		line(risky, "transport", text)
	case !s.localOnly:
		line(true, "transport", "plain HTTP: logins and pages cross the network unencrypted; turn on HTTPS (Settings, HTTPS; or --tls), or put an HTTPS reverse proxy in front")
	}
	localUsers := 0
	if s.userStore != nil {
		localUsers = s.userStore.Count()
	}
	totalUsers := len(s.users) + localUsers
	risky, text := loginSummary(s, totalUsers)
	line(risky, "login", text)
	if s.publicOnly {
		line(false, "targets", "public addresses only (private, loopback, link-local and cloud-metadata addresses are refused)")
	}
	if canEdit(totalUsers > 0, s.localOnly) {
		line(false, "editing", "on (admins can change targets in the web UI)")
	} else {
		line(false, "editing", "off (read-only: configure a login or use --localhost)")
	}
	if s.cfg.StatsToken != "" {
		line(false, "zabbix", "on: GET /api/stats with a read-only token")
	} else {
		line(false, "zabbix", "off")
	}
	if runningAsRoot() {
		line(true, "account", "running as root: a flaw anywhere is a flaw with full control of this machine; use an ordinary account")
	}
	switch {
	case s.probesOffPublic:
		line(false, "probes", "off (--public-only: external probers are not loaded)")
	case !s.probes:
		line(false, "probes", "off (--no-probes: external probers are not loaded)")
	case len(probesLoaded) == 0:
		line(false, "probes", "on, none loaded")
	default:
		line(true, "probes", "on, running with curveping's privileges: "+strings.Join(probesLoaded, ", "))
	}
	return out
}

// tlsSummary is the transport line with HTTPS on, "" with plain HTTP. --check
// has only the plan to go by.
func tlsSummary(s setup) (bool, string) {
	if c := s.cfg.TLS.leaf(); c != nil {
		own := s.cfg.TLS.status().Mode == tlsOwn
		text := "HTTPS " + s.cfg.TLS.describe()
		if s.tls.lock != "" {
			text += " (" + s.tls.lock + ")"
		}
		return own && time.Until(c.NotAfter) < certSoon, text
	}
	switch s.tls.mode {
	case tlsSelf:
		return false, "HTTPS with a self-signed certificate"
	case tlsOwn:
		return false, "HTTPS with your own certificate"
	}
	return false, ""
}

// loginSummary is the login line of the security summary: whether it
// deserves a second look, and the words. Every issue with the login is
// named, not just the first.
func loginSummary(s setup, totalUsers int) (bool, string) {
	switch {
	case totalUsers > 0:
		var issues []string
		if weak := weakPasswords(s.users); weak > 0 {
			issues = append(issues, fmt.Sprintf("%d password(s) shorter than %d characters", weak, minPasswordLen))
		}
		if s.cliPasswd {
			issues = append(issues, "the password is on the command line, visible in ps")
		}
		text := fmt.Sprintf("on, %d user(s)", totalUsers)
		if len(issues) > 0 {
			text += "; " + strings.Join(issues, "; ")
		}
		return len(issues) > 0, text
	case s.localOnly:
		return false, "off (only this machine can connect; put a reverse proxy with login in front)"
	default:
		return true, "OFF: anyone who can reach the port can see the charts"
	}
}

// runCheck is --check: it reports on the configuration and the machine and exits
// without starting anything. 0 means curveping would start; 1 means it would not.
func runCheck(w io.Writer, s setup, problems []error) int {
	fmt.Fprintln(w, "curveping --check: nothing is started; this only reports.")
	fmt.Fprintln(w)
	fmt.Fprintln(w, "configuration")
	if len(problems) == 0 {
		fmt.Fprintln(w, "  ok    flags, login and tokens")
	}
	for _, p := range problems {
		fmt.Fprintf(w, "  FAIL  %v\n", p)
	}

	fmt.Fprintln(w)
	fmt.Fprintln(w, "this machine")
	machine := checkMachine(s)
	for _, c := range machine {
		status := "ok  "
		if c.err != nil {
			var mr *missingRuntime
			if errors.As(c.err, &mr) {
				status = "skip"
			} else {
				status = "FAIL"
			}
		}
		detail := c.detail
		if c.err != nil {
			detail = c.err.Error()
		}
		fmt.Fprintf(w, "  %s  %-9s %s\n", status, c.name, detail)
	}

	var loaded []string
	for _, c := range machine {
		loaded = append(loaded, c.probes...)
	}
	fmt.Fprintln(w)
	fmt.Fprintln(w, "security summary")
	for _, l := range securitySummary(s, loaded) {
		fmt.Fprintln(w, "  "+l)
	}

	failed := len(problems)
	for _, c := range machine {
		if c.err != nil && !c.warnOnly {
			failed++
		}
	}
	fmt.Fprintln(w)
	if failed > 0 {
		fmt.Fprintf(w, "result: curveping would NOT start (%d problem(s) above)\n", failed)
		return 1
	}
	fmt.Fprintln(w, "result: curveping would start")
	return 0
}

type machineCheck struct {
	name, detail string
	err          error
	warnOnly     bool     // reported, but curveping would still start (a skipped plugin)
	probes       []string // the plugins that would load
}

// checkMachine looks at what the start-up needs from this machine, without changing
// anything: the database is opened read-only and never migrated.
func checkMachine(s setup) []machineCheck {
	var out []machineCheck

	dataErr := checkDataDir(s.cfg.DataDir)
	out = append(out, machineCheck{name: "data", detail: s.cfg.DataDir + " is writable", err: dataErr})

	if v, err := databaseVersion(s.cfg.DataDir); err != nil {
		out = append(out, machineCheck{name: "database", err: err})
	} else if v < 0 {
		out = append(out, machineCheck{name: "database", detail: "none yet; a new one will be created"})
	} else if v > schemaVersion() {
		out = append(out, machineCheck{name: "database",
			err: fmt.Errorf("schema version %d was written by a newer curveping (this one knows up to %d)", v, schemaVersion())})
	} else {
		detail := fmt.Sprintf("schema version %d", v)
		if v < schemaVersion() {
			detail += fmt.Sprintf(", will be upgraded to %d at start; a copy is saved first as curveping.db.bak-v%d", schemaVersion(), v)
		}
		out = append(out, machineCheck{name: "database", detail: detail})
	}

	if ln, err := net.Listen("tcp", s.cfg.Listen); err != nil {
		out = append(out, machineCheck{name: "port", err: fmt.Errorf("cannot listen on %s: %v", s.cfg.Listen, err)})
	} else {
		ln.Close()
		out = append(out, machineCheck{name: "port", detail: s.cfg.Listen + " is free"})
	}

	if s.tls.mode != "" {
		out = append(out, checkTLS(s))
	}

	out = append(out, checkRegistration(s.cfg.DataDir, licenseKeys, time.Now()))

	if s.probes {
		out = append(out, checkProbes(resolveProbesDir())...)
	}
	return out
}

// checkTLS reports how the page would be served. A certificate put in through
// the web UI that cannot be used is a warning: a self-signed one takes its
// place. One given on the command line that cannot be read is refused in
// prepare already; outside its dates it is served, with a warning.
func checkTLS(s setup) machineCheck {
	c := machineCheck{name: "https", warnOnly: true}
	switch {
	case s.tls.problem != "":
		c.err = errors.New(s.tls.problem)
	case s.tls.mode == tlsOff:
		c.detail = "off, plain HTTP"
	case s.tls.mode == tlsSelf:
		c.detail = "on, self-signed certificate"
	case s.tls.cert != "":
		c.detail = "on, " + s.tls.cert
		if cert, err := loadCertFiles(s.tls.cert, s.tls.key); err == nil {
			if err := certDates(cert.Leaf, time.Now()); err != nil {
				c.err = fmt.Errorf("%w; it would be served all the same", err)
			}
		}
	default:
		c.detail = "on, your own certificate"
		if _, err := loadSavedCert(s.cfg.DataDir); err != nil {
			c.err = fmt.Errorf("your own certificate cannot be used, a self-signed one would be served: %v", err)
		}
	}
	return c
}

// checkRegistration reports the installed registration key. A key that cannot
// be used is a warning: curveping starts, unregistered.
func checkRegistration(dir string, keys []string, now time.Time) machineCheck {
	i := loadRegistration(dir, keys).info(now)
	c := machineCheck{name: "register", warnOnly: true}
	switch {
	case i.Problem != "":
		c.err = errors.New(i.Problem + "; curveping runs unregistered")
	case i.Expired:
		c.err = fmt.Errorf("key %s for %q expired on %s; curveping runs unregistered", i.ID, i.Licensee, time.Unix(i.Expires, 0).UTC().Format("2006-01-02"))
	case i.Registered:
		c.detail = fmt.Sprintf("registered to %q, clusters up to %d nodes", i.Licensee, i.Nodes)
	default:
		c.detail = fmt.Sprintf("not registered; clusters run up to %d nodes", i.NodeLimit)
	}
	return c
}

// checkDataDir says whether the data directory exists and can be written, or can be
// created. It writes one empty file and removes it again.
func checkDataDir(dir string) error {
	fi, err := os.Stat(dir)
	if errors.Is(err, os.ErrNotExist) {
		parent := filepath.Dir(filepath.Clean(dir))
		if err := writable(parent); err != nil {
			return fmt.Errorf("%s does not exist and cannot be created: %v", dir, err)
		}
		return nil
	}
	if err != nil {
		return err
	}
	if !fi.IsDir() {
		return fmt.Errorf("%s is not a directory", dir)
	}
	return writable(dir)
}

func writable(dir string) error {
	f, err := os.CreateTemp(dir, ".curveping-check-*")
	if err != nil {
		return err
	}
	name := f.Name()
	f.Close()
	return os.Remove(name)
}

// databaseVersion reads the schema version without changing the file: read-only,
// no migration. -1 means there is no database yet.
func databaseVersion(dir string) (int, error) {
	path := filepath.Join(dir, "curveping.db")
	if _, err := os.Stat(path); errors.Is(err, os.ErrNotExist) {
		return -1, nil
	}
	db, err := sql.Open("sqlite3", "file:"+path+"?mode=ro")
	if err != nil {
		return 0, err
	}
	defer db.Close()
	var v int
	if err := db.QueryRow(`PRAGMA user_version`).Scan(&v); err != nil {
		return 0, fmt.Errorf("cannot read %s: %v", path, err)
	}
	return v, nil
}

// checkProbes reports on each plugin directory exactly as the loader would treat it.
// A plugin that would be skipped is reported but does not stop curveping, so it is a
// warning, not a failure.
func checkProbes(dir string) []machineCheck {
	fi, err := os.Stat(dir)
	if err != nil {
		return []machineCheck{{name: "probes", warnOnly: true,
			err: fmt.Errorf("%s/ cannot be read (%v); no plugin would load", dir, err)}}
	}
	if why := untrusted(fi); why != "" {
		return []machineCheck{{name: "probes", warnOnly: true,
			err: fmt.Errorf("%s/ is %s; no plugin would load", dir, why)}}
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return []machineCheck{{name: "probes", warnOnly: true, err: err}}
	}
	var out []machineCheck
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		m, _, err := inspectProbe(filepath.Join(dir, e.Name()))
		if err != nil {
			out = append(out, machineCheck{name: "probe", warnOnly: true,
				err: fmt.Errorf("%s would be skipped: %w", e.Name(), err)})
			continue
		}
		out = append(out, machineCheck{name: "probe", detail: m.Type + " would load", probes: []string{m.Type}})
	}
	if len(out) == 0 {
		out = append(out, machineCheck{name: "probes", detail: dir + "/ holds no plugins"})
	}
	return out
}

// genToken writes a new random token to path, readable by its owner only. It never
// overwrites a file (an existing token may be in use) and never prints the token:
// it would end up in the terminal's scrollback and in logs.
func genToken(w io.Writer, path string) error {
	b := make([]byte, 32) // 256 bits from the operating system's CSPRNG
	if _, err := rand.Read(b); err != nil {
		return err
	}
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		if errors.Is(err, os.ErrExist) {
			return fmt.Errorf("%s already exists; not overwriting it (it may be in use). Remove it first, or choose another path", path)
		}
		return err
	}
	if _, err := f.WriteString(hex.EncodeToString(b) + "\n"); err != nil {
		f.Close()
		os.Remove(path)
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	fmt.Fprintf(w, "wrote a new 64-character token to %s (readable by you only).\n", path)
	fmt.Fprintf(w, "start curveping with it:\n  CURVEPING_ZABBIX_TOKEN_FILE=%s ./cping --zabbix\n", path)
	fmt.Fprintf(w, "and give the same token to the Zabbix template ({$CURVEPING.TOKEN}).\n")
	return nil
}

// minPasswordLen is the shortest password not flagged as weak: the minimum length.
const minPasswordLen = 8

// weakPasswords counts the passwords shorter than minPasswordLen. A short one is
// warned about, not refused: refusing would stop a running setup at its next start.
func weakPasswords(users map[string]string) int {
	n := 0
	for _, pw := range users {
		if len([]rune(pw)) < minPasswordLen {
			n++
		}
	}
	return n
}

// runningAsRoot is a variable so tests can pretend.
var runningAsRoot = func() bool { return os.Geteuid() == 0 }

// resolveListen turns --localhost, --listen and --port into the address to
// bind and whether only this machine can reach it. The default is unchanged:
// every interface on port 8518. A loopback --listen (127.0.0.1, ::1,
// localhost) counts as local-only, exactly like --localhost, so editing
// without a login and the security summary follow the address actually
// bound. Ambiguous or conflicting forms are refused with the correction,
// never silently reinterpreted.
func resolveListen(f startFlags) (addr string, localOnly bool, err error) {
	host, port := "0.0.0.0", 8518
	if f.localOnly {
		host = "127.0.0.1"
	}
	if f.portSaid {
		if f.port < 1 || f.port > 65535 {
			return "", false, fmt.Errorf("--port must be 1-65535 (got %d); for example --port=9000", f.port)
		}
		port = f.port
	}
	if f.listen != "" {
		h, p, hasPort, err := parseListen(f.listen)
		if err != nil {
			return "", false, err
		}
		if hasPort {
			if f.portSaid && p != f.port {
				return "", false, fmt.Errorf("--listen=%s and --port=%d disagree on the port; give only one of them", f.listen, f.port)
			}
			port = p
		}
		if f.localOnly && !isLoopbackHost(h) {
			return "", false, fmt.Errorf("--localhost and --listen=%s disagree; drop --localhost to listen on %s, or drop --listen to stay on 127.0.0.1", f.listen, h)
		}
		host = h
	}
	return net.JoinHostPort(host, strconv.Itoa(port)), isLoopbackHost(host), nil
}

// parseListen reads one --listen value: a host (IP address or name), a
// host:port, a bare :port (every interface), or a bracketed IPv6 address
// with or without a port.
func parseListen(raw string) (host string, port int, hasPort bool, err error) {
	v := strings.TrimSpace(raw)
	bad := func(why string) (string, int, bool, error) {
		return "", 0, false, fmt.Errorf("--listen=%s: %s; use a host, host:port or :port, for example --listen=127.0.0.1:9000", raw, why)
	}
	if v == "" {
		return bad("the address is empty")
	}
	if strings.Contains(v, "://") {
		return bad("that is a URL, not a listen address (drop the scheme)")
	}
	if strings.ContainsAny(v, "/ \t") {
		return bad("that is not a host or host:port")
	}
	if h, p, splitErr := net.SplitHostPort(v); splitErr == nil {
		if p == "" {
			return bad("the port is missing")
		}
		n, convErr := strconv.Atoi(p)
		if convErr != nil || n < 1 || n > 65535 {
			return bad(fmt.Sprintf("port %q is not 1-65535", p))
		}
		host, port, hasPort = h, n, true
	} else if strings.HasPrefix(v, "[") && strings.HasSuffix(v, "]") {
		host = v[1 : len(v)-1]
	} else if net.ParseIP(v) != nil {
		host = v
	} else if strings.Contains(v, ":") {
		return bad("that is not a valid host:port (an IPv6 address needs brackets, such as [::1]:9000)")
	} else {
		host = v
	}
	if host == "" {
		host = "0.0.0.0" // :9000 — every interface, the given port
	}
	if net.ParseIP(host) == nil && (numericButNotIP(host) || !validHostname(host)) {
		return bad(fmt.Sprintf("%q is not an IP address or host name", host))
	}
	return host, port, hasPort, nil
}

// isLoopbackHost reports whether binding host keeps curveping reachable from
// this machine only.
func isLoopbackHost(host string) bool {
	if strings.EqualFold(host, "localhost") {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

// validHostname is the plain DNS shape: labels of letters, digits and inner
// hyphens, dot-separated.
func validHostname(h string) bool {
	if len(h) == 0 || len(h) > 253 {
		return false
	}
	for _, label := range strings.Split(h, ".") {
		if len(label) == 0 || len(label) > 63 || label[0] == '-' || label[len(label)-1] == '-' {
			return false
		}
		for _, r := range label {
			if !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '-') {
				return false
			}
		}
	}
	return true
}

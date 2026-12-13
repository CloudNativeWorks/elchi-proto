package componentconfig

import (
	"errors"
	"fmt"
	"net"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"unicode"
)

// The rules below are Elchi OS's (internal/setup/wafsink.go, aigwsink.go,
// schema.go), so a value the console accepts and one the control plane
// accepts are the same values.

var hostOrIPRe = regexp.MustCompile(`^([A-Za-z0-9]([A-Za-z0-9-]{0,61}[A-Za-z0-9])?(\.[A-Za-z0-9]([A-Za-z0-9-]{0,61}[A-Za-z0-9])?)*|[0-9A-Fa-f:.]+|\[[0-9A-Fa-f:.]+\])$`)

// identRe is a ClickHouse table name the sidecars interpolate unquoted
// (elchi-ai-gateway internal/chstore identRe, the same expression).
var identRe = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

// hasControl reports a control character or whitespace: none belongs in a DSN
// or an endpoint, and a newline would end the YAML scalar it is written into.
func hasControl(s string) bool {
	return strings.IndexFunc(s, func(r rune) bool { return unicode.IsControl(r) || unicode.IsSpace(r) }) >= 0
}

// splitHostPort checks host:port: a host name or an address (IPv6 in
// brackets) and a port.
func splitHostPort(hp string) (string, int, error) {
	host, port, err := net.SplitHostPort(hp)
	if err != nil {
		return "", 0, fmt.Errorf("%q is not host:port", hp)
	}
	if host == "" || !hostOrIPRe.MatchString(host) {
		return "", 0, fmt.Errorf("%q is not a host name or address", host)
	}
	n, err := strconv.Atoi(port)
	if err != nil || n < 1 || n > 65535 {
		return "", 0, fmt.Errorf("port %q must be 1-65535", port)
	}
	return host, n, nil
}

// ValidHostPort checks host:port without a scheme (the sidecars' OTLP/gRPC
// exporters add their own).
func ValidHostPort(ep string) error {
	switch {
	case strings.Contains(ep, "://"):
		return fmt.Errorf("%q: give host:port, without a scheme", ep)
	case hasControl(ep) || len(ep) > 300:
		return fmt.Errorf("%q is not host:port", ep)
	}
	_, _, err := splitHostPort(ep)
	return err
}

// ValidHost checks a host name or an address.
func ValidHost(h string) error {
	if h == "" || len(h) > 253 || !hostOrIPRe.MatchString(h) {
		return fmt.Errorf("%q is not a host name or address", h)
	}
	return nil
}

// ValidClickHouseDSN checks a clickhouse://user:password@host:port/database
// DSN the way the sidecars' driver reads it.
func ValidClickHouseDSN(dsn string) error {
	if hasControl(dsn) || len(dsn) > 1024 {
		return errors.New("the DSN contains whitespace or control characters")
	}
	u, err := url.Parse(dsn)
	if err != nil {
		// url's own message quotes the DSN, password and all.
		return errors.New("the DSN does not parse as a URL")
	}
	if u.Scheme != "clickhouse" {
		return fmt.Errorf("the scheme must be clickhouse://, not %s://", u.Scheme)
	}
	if u.Port() == "" {
		return errors.New("the DSN needs a port (the native protocol's, usually 9000, or 9440 with TLS)")
	}
	if _, _, err := splitHostPort(u.Host); err != nil {
		return err
	}
	if db := strings.Trim(u.Path, "/"); strings.Contains(db, "/") {
		return fmt.Errorf("database %q: one name after the host", db)
	}
	return nil
}

// ClickHouseDSN builds the DSN from its parts, escaping the user and the
// password (an @, a : or a / in a password would otherwise end it early).
// tls asks the driver for the TLS native port (secure=true).
func ClickHouseDSN(hostport, database, user, password string, tls bool) string {
	u := url.URL{Scheme: "clickhouse", Host: hostport, Path: "/" + strings.Trim(database, "/")}
	if password != "" {
		u.User = url.UserPassword(user, password)
	} else if user != "" {
		u.User = url.User(user)
	}
	if tls {
		u.RawQuery = "secure=true"
	}
	return u.String()
}

// DSNParts is a DSN taken apart (the password is not returned).
type DSNParts struct {
	HostPort, Database, User string
	HasPassword, TLS         bool
}

// SplitClickHouseDSN takes a DSN apart for display and comparison.
func SplitClickHouseDSN(dsn string) (DSNParts, error) {
	u, err := url.Parse(dsn)
	if err != nil {
		return DSNParts{}, errors.New("the DSN does not parse as a URL")
	}
	p := DSNParts{HostPort: u.Host, Database: strings.Trim(u.Path, "/"), TLS: u.Query().Get("secure") == "true"}
	if u.User != nil {
		p.User = u.User.Username()
		_, p.HasPassword = u.User.Password()
	}
	if u.Query().Has("password") {
		p.HasPassword = true
	}
	return p, nil
}

// MaskDSN is the DSN with its password replaced by Sentinel, for every place
// it is shown.
func MaskDSN(dsn string) string {
	if dsn == "" {
		return ""
	}
	u, err := url.Parse(dsn)
	if err != nil {
		return Sentinel
	}
	// clickhouse-go also takes the password as a query parameter.
	if q := u.Query(); q.Has("password") {
		q.Set("password", "MASKEDQ")
		u.RawQuery = q.Encode()
	}
	if u.User != nil {
		if _, ok := u.User.Password(); ok {
			// url escapes a literal * in the user info; mark, then swap.
			u.User = url.UserPassword(u.User.Username(), "MASKED")
		}
	}
	return strings.NewReplacer(":MASKED@", ":"+Sentinel+"@", "password=MASKEDQ", "password="+Sentinel).Replace(u.String())
}

// ValidOTLPURL checks an OTLP/gRPC endpoint URL: http:// or https://, a host
// and a port, nothing after them.
func ValidOTLPURL(ep string) error {
	if hasControl(ep) || len(ep) > 300 {
		return fmt.Errorf("%q is not a URL", ep)
	}
	if !strings.Contains(ep, "://") { // host:port alone does not parse as a URL
		return fmt.Errorf("%q: give https://host:port (http:// for a collector without TLS)", ep)
	}
	u, err := url.Parse(ep)
	if err != nil {
		return fmt.Errorf("%q is not a URL", ep)
	}
	if u.Scheme != "https" && u.Scheme != "http" {
		return fmt.Errorf("%q: give https://host:port (http:// for a collector without TLS)", ep)
	}
	if u.User != nil || (u.Path != "" && u.Path != "/") || u.RawQuery != "" || u.Fragment != "" {
		return fmt.Errorf("%q: give the scheme, host and port only", ep)
	}
	_, _, err = splitHostPort(u.Host)
	return err
}

// ValidHTTPURL checks an http(s) URL with a host (an index or archive URL).
func ValidHTTPURL(s string) error {
	if hasControl(s) || len(s) > 1024 {
		return fmt.Errorf("%q is not a URL", s)
	}
	u, err := url.Parse(s)
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" {
		return fmt.Errorf("%q: give an http:// or https:// URL", s)
	}
	return nil
}

// ValidTable checks a ClickHouse table name.
func ValidTable(s string) error {
	if !identRe.MatchString(s) {
		return fmt.Errorf("%q: a table name is letters, digits and _ (not starting with a digit)", s)
	}
	return nil
}

// ValidLoopbackHostPort checks host:port on a loopback address.
func ValidLoopbackHostPort(s string) error {
	host, _, err := splitHostPort(s)
	if err != nil {
		return err
	}
	if ip := net.ParseIP(strings.Trim(host, "[]")); host != "localhost" && (ip == nil || !ip.IsLoopback()) {
		return fmt.Errorf("%q must be a loopback address", s)
	}
	return nil
}

// ValidAbsPath checks an absolute file path.
func ValidAbsPath(s string) error {
	if !strings.HasPrefix(s, "/") || hasControl(s) || len(s) > 4096 {
		return fmt.Errorf("%q: give an absolute path", s)
	}
	return nil
}

// ValidVersion checks a release version (vX.Y.Z with an optional suffix).
var versionRe = regexp.MustCompile(`^v[0-9]+\.[0-9]+\.[0-9]+([-+][0-9A-Za-z.-]+)?$`)

func ValidVersion(s string) error {
	if !versionRe.MatchString(s) {
		return fmt.Errorf("%q: give a version like v1.3.0", s)
	}
	return nil
}

// ValidSHA256 checks a lowercase hex sha256.
var sha256Re = regexp.MustCompile(`^[0-9a-f]{64}$`)

func ValidSHA256(s string) error {
	if !sha256Re.MatchString(s) {
		return errors.New("give 64 lowercase hex characters")
	}
	return nil
}

// ValidHeaderName checks an HTTP header name.
var headerRe = regexp.MustCompile(`^[A-Za-z0-9!#$%&'*+.^_` + "`" + `|~-]{1,128}$`)

func ValidHeaderName(s string) error {
	if !headerRe.MatchString(s) {
		return fmt.Errorf("%q is not a header name", s)
	}
	return nil
}

// ValidPlainText checks a single-line value without control characters.
func ValidPlainText(s string) error {
	if strings.IndexFunc(s, unicode.IsControl) >= 0 || len(s) > 1024 {
		return errors.New("a single line, without control characters")
	}
	return nil
}

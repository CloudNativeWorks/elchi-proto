package componentconfig

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"sort"
	"strings"
	"time"
)

// Sentinel is what a read shows in place of a credential; an update that
// sends it back means "keep the stored value". It is the control plane's
// secretredact.RedactionSentinel.
const Sentinel = "***REDACTED***"

// Kind is a key's value type.
type Kind string

const (
	KindString    Kind = "string"
	KindInt       Kind = "int"
	KindFloat     Kind = "float"
	KindBool      Kind = "bool"
	KindDuration  Kind = "duration" // a Go duration string: "5s", "1m30s"
	KindEnum      Kind = "enum"
	KindStringMap Kind = "map" // string → string
)

// Key is one editable (or shown) key of a component's file.
type Key struct {
	Path   string `json:"path"`
	Kind   Kind   `json:"kind"`
	Group  string `json:"group"`
	Help   string `json:"help"`
	Secret bool   `json:"secret,omitempty"`
	// Enum lists the accepted values of a KindEnum key.
	Enum []string `json:"enum,omitempty"`
	// Min/Max bound an int, float or duration (a duration in seconds);
	// HasMin/HasMax say whether they apply.
	Min    float64 `json:"min,omitempty"`
	Max    float64 `json:"max,omitempty"`
	HasMin bool    `json:"has_min,omitempty"`
	HasMax bool    `json:"has_max,omitempty"`
	// Format names the extra rule a string must meet (dsn, host_port,
	// otlp_url, http_url, table, loopback_host_port, abs_path, version,
	// sha256, header, host, text); the UI shows a hint for it.
	Format string `json:"format,omitempty"`
	// Required: an empty value is refused (the process does not start without it).
	Required bool `json:"required,omitempty"`
	// ReadOnly: the agent manages the key itself; it is shown, never edited.
	ReadOnly bool `json:"read_only,omitempty"`
	// OSOwned: Elchi OS's setup document owns the key (its console and
	// `elchi-setup apply` write it); it is refused on an Elchi OS box.
	OSOwned bool `json:"os_owned,omitempty"`
	// CommitConfirm: changing it can cut the agent off the control plane, so
	// the agent keeps the previous file until it has registered again.
	CommitConfirm bool `json:"commit_confirm,omitempty"`
	// Note says what applying the key means beyond a restart.
	Note string `json:"note,omitempty"`
	// Env and Flag are the environment variable and command-line flag that
	// win over the file when they are set (the agent reports them).
	Env  string `json:"env,omitempty"`
	Flag string `json:"flag,omitempty"`

	check func(string) error
}

// Keys is the component's schema, in display order.
func Keys(c Component) []Key {
	switch c {
	case Shield:
		return shieldKeys
	case AIGateway:
		return aigwKeys
	case Agent:
		return agentKeys
	}
	return nil
}

// Lookup finds a key of c by its dotted path.
func Lookup(c Component, path string) (Key, bool) {
	for _, k := range Keys(c) {
		if k.Path == path {
			return k, true
		}
	}
	return Key{}, false
}

// ParseValue decodes valueJSON for k and checks it. The result is the value
// to write into the YAML file: string, int64, float64, bool or
// map[string]string (a duration stays the string it was given).
func ParseValue(k Key, valueJSON string) (any, error) {
	dec := json.NewDecoder(bytes.NewReader([]byte(valueJSON)))
	dec.UseNumber()
	var raw any
	if err := dec.Decode(&raw); err != nil {
		return nil, fmt.Errorf("%s: not JSON: %v", k.Path, err)
	}
	if dec.More() {
		return nil, fmt.Errorf("%s: one JSON value expected", k.Path)
	}
	v, err := k.parse(raw)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", k.Path, err)
	}
	return v, nil
}

func (k Key) parse(raw any) (any, error) {
	switch k.Kind {
	case KindString, KindEnum, KindDuration:
		s, ok := raw.(string)
		if !ok {
			return nil, errors.New("a string is expected")
		}
		if k.Secret && s == Sentinel {
			return s, nil // "keep the stored value": resolved by the side that has it
		}
		return s, k.checkString(s)
	case KindInt:
		n, ok := raw.(json.Number)
		if !ok {
			return nil, errors.New("a number is expected")
		}
		i, err := n.Int64()
		if err != nil {
			return nil, errors.New("a whole number is expected")
		}
		return i, k.checkRange(float64(i))
	case KindFloat:
		n, ok := raw.(json.Number)
		if !ok {
			return nil, errors.New("a number is expected")
		}
		f, err := n.Float64()
		if err != nil || math.IsNaN(f) || math.IsInf(f, 0) {
			return nil, errors.New("a number is expected")
		}
		return f, k.checkRange(f)
	case KindBool:
		b, ok := raw.(bool)
		if !ok {
			return nil, errors.New("true or false is expected")
		}
		return b, nil
	case KindStringMap:
		m, ok := raw.(map[string]any)
		if !ok {
			return nil, errors.New("an object of strings is expected")
		}
		out := make(map[string]string, len(m))
		for name, v := range m {
			s, ok := v.(string)
			if !ok {
				return nil, fmt.Errorf("%q: a string is expected", name)
			}
			if err := ValidHeaderName(name); err != nil {
				return nil, err
			}
			if s != Sentinel {
				if err := ValidPlainText(s); err != nil {
					return nil, fmt.Errorf("%q: %w", name, err)
				}
			}
			out[name] = s
		}
		return out, nil
	}
	return nil, fmt.Errorf("unknown kind %q", k.Kind)
}

func (k Key) checkString(s string) error {
	switch k.Kind {
	case KindEnum:
		for _, e := range k.Enum {
			if s == e {
				return nil
			}
		}
		return fmt.Errorf("%q: one of %s", s, strings.Join(k.Enum, ", "))
	case KindDuration:
		d, err := time.ParseDuration(s)
		if err != nil {
			return fmt.Errorf("%q is not a duration (like 5s or 1m30s)", s)
		}
		return k.checkRange(d.Seconds())
	}
	if s == "" {
		if k.Required {
			return errors.New("a value is required")
		}
		return nil // an empty string clears the setting (the default applies)
	}
	if k.check != nil {
		return k.check(s)
	}
	return ValidPlainText(s)
}

func (k Key) checkRange(f float64) error {
	unit := ""
	if k.Kind == KindDuration {
		unit = "s"
	}
	if k.HasMin && f < k.Min {
		return fmt.Errorf("at least %g%s", k.Min, unit)
	}
	if k.HasMax && f > k.Max {
		return fmt.Errorf("at most %g%s", k.Max, unit)
	}
	return nil
}

// Mask returns v as it may be shown: a credential becomes Sentinel (a DSN
// keeps everything but its password), a map of credentials keeps its names.
func Mask(k Key, v any) any {
	if !k.Secret || v == nil {
		return v
	}
	switch t := v.(type) {
	case string:
		if t == "" {
			return t
		}
		if k.Format == "dsn" {
			return MaskDSN(t)
		}
		return Sentinel
	case map[string]string:
		out := make(map[string]string, len(t))
		for name := range t {
			out[name] = Sentinel
		}
		return out
	case map[string]any:
		out := make(map[string]any, len(t))
		for name := range t {
			out[name] = Sentinel
		}
		return out
	}
	return Sentinel
}

// Schema is every component's keys, as the control plane serves it to the UI.
func Schema() map[Component][]Key {
	out := map[Component][]Key{}
	for _, c := range Components() {
		out[c] = Keys(c)
	}
	return out
}

// Paths lists c's key paths, sorted (tests, drift checks).
func Paths(c Component) []string {
	var out []string
	for _, k := range Keys(c) {
		out = append(out, k.Path)
	}
	sort.Strings(out)
	return out
}

// ---- helpers building the tables -------------------------------------------

func rng(min, max float64) func(*Key) {
	return func(k *Key) { k.Min, k.Max, k.HasMin, k.HasMax = min, max, true, true }
}

func atLeast(min float64) func(*Key) {
	return func(k *Key) { k.Min, k.HasMin = min, true }
}

func format(name string, check func(string) error) func(*Key) {
	return func(k *Key) { k.Format, k.check = name, check }
}

func key(path string, kind Kind, group, help string, opts ...func(*Key)) Key {
	k := Key{Path: path, Kind: kind, Group: group, Help: help}
	for _, o := range opts {
		o(&k)
	}
	return k
}

func required(k *Key)      { k.Required = true }
func secret(k *Key)        { k.Secret = true }
func readOnly(k *Key)      { k.ReadOnly = true }
func osOwned(k *Key)       { k.OSOwned = true }
func commitConfirm(k *Key) { k.CommitConfirm = true }

func enum(values ...string) func(*Key) { return func(k *Key) { k.Enum = values } }
func note(s string) func(*Key)         { return func(k *Key) { k.Note = s } }
func env(name string) func(*Key)       { return func(k *Key) { k.Env = name } }
func flag(name string) func(*Key)      { return func(k *Key) { k.Flag = name } }

var (
	dsn        = format("dsn", ValidClickHouseDSN)
	hostPort   = format("host_port", ValidHostPort)
	otlpURL    = format("otlp_url", ValidOTLPURL)
	httpURL    = format("http_url", ValidHTTPURL)
	table      = format("table", ValidTable)
	loopback   = format("loopback_host_port", ValidLoopbackHostPort)
	absPath    = format("abs_path", ValidAbsPath)
	version    = format("version", ValidVersion)
	sha        = format("sha256", ValidSHA256)
	header     = format("header", ValidHeaderName)
	host       = format("host", ValidHost)
	tableGrant = note("The stack's edge ClickHouse user is granted on the default table names only; another name needs its own grant.")
)

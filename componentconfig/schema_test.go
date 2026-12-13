package componentconfig

import (
	"reflect"
	"strings"
	"testing"

	client "github.com/CloudNativeWorks/elchi-proto/client"
)

func TestComponentsRoundTripTheWireEnum(t *testing.T) {
	for _, c := range Components() {
		if !c.Valid() || FromProto(c.Proto()) != c || c.Unit() != string(c)+".service" {
			t.Fatalf("%s: valid=%v proto=%v unit=%q", c, c.Valid(), c.Proto(), c.Unit())
		}
	}
	if FromProto(client.ConfigComponent_CONFIG_COMPONENT_UNSPECIFIED) != "" || Component("x").Valid() {
		t.Fatal("unknown components must not resolve")
	}
}

// Every table is the component's file struct: these are its keys, no more,
// no less (a key the struct does not have would stop the process at start —
// both sidecars load their file with KnownFields).
func TestSchemaPathsAreTheFileStructs(t *testing.T) {
	want := map[Component][]string{
		Shield: {"audit.clickhouse_batch_size", "audit.clickhouse_dsn", "audit.clickhouse_table", "audit.clickhouse_ttl_days",
			"audit.exporter", "audit.max_per_sec", "audit.otel_endpoint", "audit.otel_insecure",
			"metrics.otlp_endpoint", "metrics.otlp_insecure"},
		AIGateway: {"extproc.admin_port", "extproc.binary", "extproc.endpoint_prefixes", "extproc.index_url", "extproc.log_level",
			"extproc.sha256", "extproc.version", "extproc.version_string", "project",
			"requests.enabled", "requests.forward.endpoint", "requests.forward.headers", "requests.forward.insecure",
			"requests.receiver_addr", "requests.table",
			"telemetry.metrics_otlp_ca_cert", "telemetry.metrics_otlp_endpoint", "telemetry.metrics_otlp_headers", "telemetry.metrics_otlp_insecure",
			"usage.clickhouse_dsn", "usage.clickhouse_table", "usage.clickhouse_ttl_days", "usage.gateway_header", "usage.scrape_interval"},
		Agent: {"client.archive_url", "client.bgp", "client.cloud", "client.name",
			"client.vip_health.crash_hold", "client.vip_health.crash_restarts", "client.vip_health.crash_window", "client.vip_health.drain_timeout",
			"client.vip_health.enabled", "client.vip_health.fall", "client.vip_health.hold_down", "client.vip_health.interval",
			"client.vip_health.probe_timeout", "client.vip_health.ready_wait", "client.vip_health.rise",
			"logging.compress", "logging.format", "logging.level", "logging.max_age", "logging.max_backups", "logging.max_size",
			"server.host", "server.insecure_skip_verify", "server.port", "server.timeout", "server.tls"},
	}
	for c, paths := range want {
		if got := Paths(c); !reflect.DeepEqual(got, paths) {
			t.Fatalf("%s:\n got %v\nwant %v", c, got, paths)
		}
	}
	// The token and the HA flag are never in the schema.
	for _, p := range []string{"server.token", "client.ha"} {
		if _, ok := Lookup(Agent, p); ok {
			t.Fatalf("%s must not be editable", p)
		}
	}
}

func TestParseValue(t *testing.T) {
	k := func(c Component, p string) Key {
		key, ok := Lookup(c, p)
		if !ok {
			t.Fatalf("no key %s", p)
		}
		return key
	}
	ok := []struct {
		key  Key
		json string
		want any
	}{
		{k(Shield, "audit.clickhouse_dsn"), `"clickhouse://edge:p%40ss@10.0.0.5:19000/elchi"`, "clickhouse://edge:p%40ss@10.0.0.5:19000/elchi"},
		{k(Shield, "audit.clickhouse_dsn"), `""`, ""},                       // clears it
		{k(Shield, "audit.clickhouse_dsn"), `"` + Sentinel + `"`, Sentinel}, // keep the stored one
		{k(Shield, "audit.exporter"), `"clickhouse"`, "clickhouse"},
		{k(Shield, "audit.clickhouse_ttl_days"), `30`, int64(30)},
		{k(Shield, "audit.max_per_sec"), `12.5`, 12.5},
		{k(Shield, "metrics.otlp_insecure"), `true`, true},
		{k(Shield, "metrics.otlp_endpoint"), `"otel.example.com:4317"`, "otel.example.com:4317"},
		{k(AIGateway, "telemetry.metrics_otlp_endpoint"), `"https://elchi.example.com:443"`, "https://elchi.example.com:443"},
		{k(AIGateway, "requests.forward.headers"), `{"authorization":"Bearer x"}`, map[string]string{"authorization": "Bearer x"}},
		{k(AIGateway, "usage.scrape_interval"), `"45s"`, "45s"},
		{k(AIGateway, "requests.receiver_addr"), `"127.0.0.1:9003"`, "127.0.0.1:9003"},
		{k(Agent, "client.vip_health.drain_timeout"), `"0s"`, "0s"},
		{k(Agent, "logging.level"), `"debug"`, "debug"},
	}
	for _, c := range ok {
		got, err := ParseValue(c.key, c.json)
		if err != nil || !reflect.DeepEqual(got, c.want) {
			t.Fatalf("%s %s: got %#v, %v; want %#v", c.key.Path, c.json, got, err, c.want)
		}
	}
	bad := []struct {
		key  Key
		json string
		msg  string
	}{
		{k(Shield, "audit.clickhouse_dsn"), `"http://x:9000/elchi"`, "scheme"},
		{k(Shield, "audit.clickhouse_dsn"), `"clickhouse://x/elchi"`, "port"},
		{k(Shield, "audit.clickhouse_dsn"), `"clickhouse://u:p@h:9000/a/b"`, "one name"},
		{k(Shield, "audit.clickhouse_dsn"), `"clickhouse://u:p @h:9000/a"`, "whitespace"},
		{k(Shield, "audit.exporter"), `"file"`, "one of"},
		{k(Shield, "audit.clickhouse_ttl_days"), `-1`, "at least"},
		{k(Shield, "audit.clickhouse_ttl_days"), `1.5`, "whole number"},
		{k(Shield, "audit.clickhouse_ttl_days"), `"30"`, "number"},
		{k(Shield, "metrics.otlp_endpoint"), `"https://x:4317"`, "without a scheme"},
		{k(Shield, "metrics.otlp_insecure"), `"yes"`, "true or false"},
		{k(Shield, "audit.clickhouse_table"), `"x; DROP TABLE y"`, "table name"},
		{k(AIGateway, "telemetry.metrics_otlp_endpoint"), `"x:4317"`, "https://"},
		{k(AIGateway, "requests.receiver_addr"), `"10.0.0.1:9003"`, "loopback"},
		{k(AIGateway, "requests.forward.headers"), `{"bad header":"x"}`, "header name"},
		{k(AIGateway, "requests.forward.headers"), `{"a":"x\ny"}`, "control"},
		{k(AIGateway, "usage.scrape_interval"), `"0s"`, "at least"},
		{k(AIGateway, "extproc.version"), `"1.3.0"`, "version like"},
		{k(Agent, "client.name"), `""`, "required"},
		{k(Agent, "server.host"), `"bad host"`, "host name"},
		{k(Agent, "client.vip_health.ready_wait"), `"2s"`, "at least 5s"},
		{k(Agent, "client.vip_health.drain_timeout"), `"11s"`, "at most 10s"},
		{k(Agent, "logging.level"), `"verbose"`, "one of"},
		{k(Agent, "server.port"), `70000`, "at most"},
		{k(Shield, "audit.otel_insecure"), `true false`, "one JSON value"},
	}
	for _, c := range bad {
		if _, err := ParseValue(c.key, c.json); err == nil || !strings.Contains(err.Error(), c.msg) {
			t.Fatalf("%s %s: want error containing %q, got %v", c.key.Path, c.json, c.msg, err)
		}
	}
}

// A DSN error never quotes the password.
func TestDSNErrorsDoNotLeakThePassword(t *testing.T) {
	key, _ := Lookup(Shield, "audit.clickhouse_dsn")
	for _, dsn := range []string{`"clickhouse://u:SECRETPW@h/elchi"`, `"clickhouse://u:SECRETPW@h:9000/a/b"`, `"clickhouse://u:SECRETPW@bad host:9000/a"`, `"%%%clickhouse://u:SECRETPW@"`} {
		if _, err := ParseValue(key, dsn); err == nil || strings.Contains(err.Error(), "SECRETPW") {
			t.Fatalf("%s: %v", dsn, err)
		}
	}
}

func TestMask(t *testing.T) {
	dsnKey, _ := Lookup(Shield, "audit.clickhouse_dsn")
	if got := Mask(dsnKey, "clickhouse://edge:s3cr%40t@h:9000/elchi?secure=true"); strings.Contains(got.(string), "s3cr") || !strings.Contains(got.(string), "edge:"+Sentinel+"@h:9000/elchi") {
		t.Fatalf("dsn: %v", got)
	}
	if got := Mask(dsnKey, "clickhouse://h:9000/elchi?username=u&password=s3cr"); strings.Contains(got.(string), "s3cr") {
		t.Fatalf("query password: %v", got)
	}
	if Mask(dsnKey, "") != "" {
		t.Fatal("an empty DSN stays empty")
	}
	hdr, _ := Lookup(AIGateway, "requests.forward.headers")
	if got := Mask(hdr, map[string]string{"authorization": "Bearer x"}); !reflect.DeepEqual(got, map[string]string{"authorization": Sentinel}) {
		t.Fatalf("headers: %v", got)
	}
	plain, _ := Lookup(Shield, "audit.clickhouse_table")
	if Mask(plain, "t") != "t" {
		t.Fatal("a plain key is shown as is")
	}
}

func TestDSNParts(t *testing.T) {
	dsn := ClickHouseDSN("10.0.0.5:19000", "elchi", "elchi_edge", "p@ss/w:rd", true)
	if err := ValidClickHouseDSN(dsn); err != nil {
		t.Fatal(err)
	}
	p, err := SplitClickHouseDSN(dsn)
	if err != nil || p != (DSNParts{HostPort: "10.0.0.5:19000", Database: "elchi", User: "elchi_edge", HasPassword: true, TLS: true}) {
		t.Fatalf("%+v %v", p, err)
	}
}

func TestKeyFlags(t *testing.T) {
	for _, c := range Components() {
		for _, k := range Keys(c) {
			if k.Group == "" || k.Help == "" || k.Kind == "" {
				t.Fatalf("%s %s: group, help and kind are required", c, k.Path)
			}
			if c != Agent && k.Flag == "" {
				t.Fatalf("%s %s: a sidecar key names the flag that wins over it", c, k.Path)
			}
			if k.Env == "" {
				t.Fatalf("%s %s: no env name", c, k.Path)
			}
			if (k.OSOwned || k.CommitConfirm) && c != Agent {
				t.Fatalf("%s %s: only the agent's file has OS-owned / commit-confirm keys", c, k.Path)
			}
		}
	}
	for _, p := range []string{"server.host", "server.port", "server.tls", "server.insecure_skip_verify", "server.timeout"} {
		if k, _ := Lookup(Agent, p); !k.CommitConfirm || !k.OSOwned {
			t.Fatalf("%s must be commit-confirm and OS-owned", p)
		}
	}
	if k, _ := Lookup(AIGateway, "project"); !k.ReadOnly {
		t.Fatal("the gateway's project is the agent's")
	}
}

// Every key's sample is a value its own check accepts (the e2e drift check
// writes a file of samples and hands it to the component's check-config).
func TestSampleParses(t *testing.T) {
	for _, c := range Components() {
		for _, k := range Keys(c) {
			if _, err := ParseValue(k, Sample(k)); err != nil {
				t.Errorf("%s %s: sample %s: %v", c, k.Path, Sample(k), err)
			}
		}
	}
}

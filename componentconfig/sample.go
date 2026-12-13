package componentconfig

import (
	"encoding/json"
	"fmt"
	"strings"
)

// Sample is a value k accepts, as value_json: what a test writes when it
// needs every key of a file filled. The schema's own check accepts it
// (TestSampleParses); whether the component's strict loader accepts a file
// carrying every sample is the drift check the e2e suite runs on the edge
// (`<component> check-config`), so a key the schema has and the component
// does not know is caught there.
func Sample(k Key) string {
	var v any
	switch k.Kind {
	case KindBool:
		v = true
	case KindInt:
		v = int64(sampleNum(k, 1))
	case KindFloat:
		v = sampleNum(k, 1)
	case KindDuration:
		v = fmt.Sprintf("%gs", sampleNum(k, 30))
	case KindEnum:
		v = ""
		for i := len(k.Enum) - 1; i >= 0; i-- {
			if k.Enum[i] != "" {
				v = k.Enum[i]
				break
			}
		}
	case KindStringMap:
		v = map[string]string{"x-elchi-sample": "sample"}
	default:
		v = sampleString(k)
	}
	b, _ := json.Marshal(v)
	return string(b)
}

func sampleNum(k Key, want float64) float64 {
	if k.HasMin && want < k.Min {
		want = k.Min
	}
	if k.HasMax && want > k.Max {
		want = k.Max
	}
	return want
}

func sampleString(k Key) string {
	switch k.Format {
	case "dsn":
		return ClickHouseDSN("127.0.0.1:9000", "elchi", "elchi_edge", "sample", false)
	case "host_port":
		return "127.0.0.1:4317"
	case "otlp_url":
		return "http://127.0.0.1:4317"
	case "http_url":
		return "https://archive.example.com/index.json"
	case "table":
		// the default name the path implies (the edge user's grants name them)
		return "elchi_sample_" + strings.NewReplacer(".", "_").Replace(k.Path)
	case "loopback_host_port":
		return "127.0.0.1:19102"
	case "abs_path":
		return "/etc/elchi/sample"
	case "version":
		return "v0.0.1"
	case "sha256":
		return strings.Repeat("a", 64)
	case "header":
		return "x-elchi-sample"
	case "host":
		return "127.0.0.1"
	}
	return "sample"
}

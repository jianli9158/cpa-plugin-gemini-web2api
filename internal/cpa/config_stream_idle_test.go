package cpa_test

import (
	"testing"

	"github.com/Mag1cFall/Gemini-Web2API/internal/cpa"
)

func TestParsePluginConfigStreamIdleTimeoutAndDefaults(t *testing.T) {
	_, cfgDefault, _, err := cpa.ParsePluginConfig([]byte(`data_dir: /tmp/gw-test-default`))
	if err != nil {
		t.Fatalf("ParsePluginConfig(default) failed: %v", err)
	}
	if cfgDefault.StreamIdleTimeout != "off" {
		t.Fatalf("default StreamIdleTimeout = %q, want off", cfgDefault.StreamIdleTimeout)
	}

	hasCarbon := false
	for _, m := range cfgDefault.FirstEventHedgeModels {
		if m == "gemini-carbon" {
			hasCarbon = true
			break
		}
	}
	if !hasCarbon {
		t.Fatalf("default FirstEventHedgeModels missing gemini-carbon: %v", cfgDefault.FirstEventHedgeModels)
	}

	_, cfgCustom, _, err := cpa.ParsePluginConfig([]byte(`
first_event_hedge: "20s"
first_event_timeout: "45s"
stream_idle_timeout: "180s"
`))
	if err != nil {
		t.Fatalf("ParsePluginConfig(custom) failed: %v", err)
	}
	if cfgCustom.StreamIdleTimeout != "180s" {
		t.Fatalf("custom StreamIdleTimeout = %q, want 180s", cfgCustom.StreamIdleTimeout)
	}
	if cfgCustom.FirstEventTimeout != "45s" || cfgCustom.FirstEventHedge != "20s" {
		t.Fatalf("unexpected custom timeouts: hedge=%q first=%q", cfgCustom.FirstEventHedge, cfgCustom.FirstEventTimeout)
	}
}

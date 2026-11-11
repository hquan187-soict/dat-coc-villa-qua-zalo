package main

import "testing"

func TestLoadConfig_WebhookStrictTime(t *testing.T) {
	for raw, want := range map[string]bool{"": false, "false": false, "true": true} {
		env := baseEnv()
		if raw != "" {
			env["WEBHOOK_STRICT_TIME"] = raw
		}
		c, err := loadConfig(envOf(env))
		if err != nil {
			t.Fatalf("WEBHOOK_STRICT_TIME=%q: %v", raw, err)
		}
		if c.WebhookStrictTime != want {
			t.Errorf("WEBHOOK_STRICT_TIME=%q -> strict = %v, want %v", raw, c.WebhookStrictTime, want)
		}
	}
	// A typo must stop the api instead of silently choosing a mode for a payment endpoint.
	for _, raw := range []string{"1", "TRUE", "yes", "strict"} {
		env := baseEnv()
		env["WEBHOOK_STRICT_TIME"] = raw
		if _, err := loadConfig(envOf(env)); err == nil {
			t.Errorf("WEBHOOK_STRICT_TIME=%q accepted", raw)
		}
	}
}

func TestWebhookOptions_LenientUnlessStrict(t *testing.T) {
	if got := len(webhookOptions(apiConfig{WebhookStrictTime: true}, nil)); got != 1 {
		t.Errorf("strict: %d options, want 1 (metrics only)", got)
	}
	if got := len(webhookOptions(apiConfig{}, nil)); got != 2 {
		t.Errorf("default: %d options, want 2 (metrics + lenient time)", got)
	}
}

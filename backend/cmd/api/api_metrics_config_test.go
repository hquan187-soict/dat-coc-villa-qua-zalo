package main

import "testing"

func TestLoadConfig_MetricsAddr(t *testing.T) {
	c, err := loadConfig(envOf(baseEnv()))
	if err != nil || c.MetricsAddr != defaultMetricsAddr {
		t.Fatalf("default = %q, %v", c.MetricsAddr, err)
	}
	env := baseEnv()
	env["METRICS_ADDR"] = "off"
	if c, err := loadConfig(envOf(env)); err != nil || c.MetricsAddr != "" {
		t.Fatalf("off = %q, %v", c.MetricsAddr, err)
	}
	env["METRICS_ADDR"] = "127.0.0.1:19091"
	if c, err := loadConfig(envOf(env)); err != nil || c.MetricsAddr != "127.0.0.1:19091" {
		t.Fatalf("custom = %q, %v", c.MetricsAddr, err)
	}
	env["METRICS_ADDR"] = "nope"
	if _, err := loadConfig(envOf(env)); err == nil {
		t.Fatal("bad METRICS_ADDR accepted")
	}
}

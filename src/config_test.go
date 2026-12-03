package main

import (
	"strings"
	"testing"
)

func setProvisionConfigEnv(t *testing.T, interval string) {
	t.Helper()
	t.Setenv("WIFI_RADIUS_DB", "radius.sqlite")
	t.Setenv("WIFI_DISCORD_GUILD_ID", "guild")
	t.Setenv("WIFI_DISCORD_BOT_TOKEN", "token")
	t.Setenv("WIFI_MEMBER_GROUP", "members")
	t.Setenv("WIFI_USERS_FILE", "/tmp/authorize")
	t.Setenv("FREERAD_GID", "1000")
	t.Setenv("WIFI_PROVISION_INTERVAL", interval)
}

func TestLoadConfigRejectsNonPositiveProvisionInterval(t *testing.T) {
	for _, interval := range []string{"0", "-1m"} {
		t.Run(interval, func(t *testing.T) {
			setProvisionConfigEnv(t, interval)
			_, err := loadConfig()
			if err == nil || !strings.Contains(err.Error(), "WIFI_PROVISION_INTERVAL") {
				t.Fatalf("loadConfig() error = %v, want invalid interval error", err)
			}
		})
	}
}

func TestLoadConfigAcceptsPositiveProvisionInterval(t *testing.T) {
	setProvisionConfigEnv(t, "30s")
	cfg, err := loadConfig()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.provisionInterval.String() != "30s" {
		t.Errorf("provisionInterval = %s, want 30s", cfg.provisionInterval)
	}
}

func TestLoadConfigReportsInvalidFreeradGID(t *testing.T) {
	setProvisionConfigEnv(t, "30s")
	t.Setenv("FREERAD_GID", "not-a-number")
	_, err := loadConfig()
	if err == nil || !strings.Contains(err.Error(), "整数") {
		t.Fatalf("loadConfig() error = %v, want integer GID error", err)
	}
}

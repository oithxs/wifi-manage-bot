package main

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"
)

type config struct {
	dbPath            string
	guildID           string
	authentikURL      string
	authentikToken    string
	sourceSlug        string
	tokenPrefix       string
	ssid              string
	botToken          string
	memberGroup       string
	usersFile         string
	freeradGID        int
	provisionInterval time.Duration
	webhookListen     string
	webhookToken      string
	tokenDescription  string
}

func loadConfig() (*config, error) {
	required := func(key string) (string, error) {
		value := os.Getenv(key)
		if value == "" {
			return "", fmt.Errorf("環境変数 %s がありません", key)
		}
		return value, nil
	}
	dbPath, err := required("WIFI_RADIUS_DB")
	if err != nil {
		return nil, err
	}
	guildID, err := required("WIFI_DISCORD_GUILD_ID")
	if err != nil {
		return nil, err
	}
	botToken, err := required("WIFI_DISCORD_BOT_TOKEN")
	if err != nil {
		return nil, err
	}
	authentikURL := strings.TrimRight(os.Getenv("WIFI_AUTHENTIK_URL"), "/")
	cfg := &config{
		dbPath:           dbPath,
		guildID:          guildID,
		authentikURL:     authentikURL,
		authentikToken:   os.Getenv("WIFI_AUTHENTIK_API_TOKEN"),
		sourceSlug:       envOr("WIFI_AUTHENTIK_SOURCE_SLUG", "discord"),
		tokenPrefix:      envOr("WIFI_TOKEN_PREFIX", "wifi-"),
		ssid:             envOr("WIFI_SSID", "HxS-AirLAN"),
		botToken:         botToken,
		tokenDescription: envOr("WIFI_TOKEN_DESCRIPTION", "Wi-Fi password, managed by roles/radius"),
	}
	// --- Wi-Fi 部員のプロビジョニング ---
	// 部員グループが空のときは発行しない (読み取り専用)
	cfg.memberGroup = os.Getenv("WIFI_MEMBER_GROUP")
	if cfg.memberGroup != "" {
		usersFile, err := required("WIFI_USERS_FILE")
		if err != nil {
			return nil, err
		}
		cfg.usersFile = usersFile
		// users ファイルの所有グループ (freerad)。FreeRADIUS が読めるように新しいファイルにも付ける
		freeradGID, err := strconv.Atoi(os.Getenv("FREERAD_GID"))
		if err != nil {
			return nil, fmt.Errorf("環境変数 FREERAD_GID は整数である必要があります: %w", err)
		}
		cfg.freeradGID = freeradGID
		// 同期の間隔 (取ってこられなくても次の周期で直る)
		cfg.provisionInterval = 10 * time.Minute
		if value := os.Getenv("WIFI_PROVISION_INTERVAL"); value != "" {
			interval, err := time.ParseDuration(value)
			if err != nil {
				return nil, fmt.Errorf("環境変数 WIFI_PROVISION_INTERVAL: %w", err)
			}
			if interval <= 0 {
				return nil, fmt.Errorf("環境変数 WIFI_PROVISION_INTERVAL は 0 より大きい必要があります")
			}
			cfg.provisionInterval = interval
		}
		// Authentik の Webhook (roles/authentik が送る)。トークンが空のときは定期同期だけ
		cfg.webhookToken = os.Getenv("WIFI_WEBHOOK_TOKEN")
		cfg.webhookListen = envOr("WIFI_WEBHOOK_LISTEN", ":8080")
	}
	return cfg, nil
}

func envOr(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}

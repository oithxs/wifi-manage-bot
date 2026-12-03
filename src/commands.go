// スラッシュコマンド (/connect /wifi /access-log) の実装。
package main

import (
	"fmt"
	"log"
	"strings"
	"unicode/utf16"

	"github.com/bwmarrin/discordgo"
)

// --- /connect: Authentik との連携 ---

func (b *bot) handleConnect(s *discordgo.Session, i *discordgo.InteractionCreate) {
	deferEphemeral(s, i)
	username, ok := b.linked(s, i)
	if !ok {
		return
	}
	password, err := b.authentik.wifiPassword(username)
	if err != nil {
		b.followError(s, i, "Authentik に接続できませんでした: "+errReason(err))
		return
	}
	content := fmt.Sprintf("Authentik と連携済みです: `%s`\n", username)
	if password == "" {
		content += "Wi-Fi 用の部員トークンがありません (部員登録の反映まで数分待ってください)。"
	} else {
		content += "部員登録も済んでいます。`/wifi` で Wi-Fi の接続情報を表示できます。"
	}
	followEphemeral(s, i, &discordgo.WebhookParams{Content: content})
}

// --- /wifi: Wi-Fi (PEAP-MSCHAPv2) の接続情報 ---

// handleWifi は認可ゲートを通った部員に Wi-Fi の ID とパスワードを ephemeral
// で送る。パスワードは Authentik の部員トークン (wifi-<username>) の key。
// ログにはパスワードを残さない
func (b *bot) handleWifi(s *discordgo.Session, i *discordgo.InteractionCreate) {
	deferEphemeral(s, i)
	username, password, ok := b.authorize(s, i)
	if !ok {
		return
	}
	log.Printf("sent wifi credentials to %s (id %s)", username, interactionUser(i).ID)
	content := fmt.Sprintf(
		"Wi-Fi (`%s`) の接続情報です。**このメッセージはあなたにしか見えません。**\n"+
			"- ID (identity): `%s`\n"+
			"- パスワード: ||`%s`||\n\n"+
			"端末の Wi-Fi 設定では WPA/WPA2-Enterprise、EAP 方式 = **PEAP**、"+
			"内側の認証 = **MSCHAPv2**、CA 証明書 = 「システム標準 / 指定しない」を選び、"+
			"上の ID とパスワードを入力してください。\n\n",
		b.cfg.ssid, username, password)
	followEphemeral(s, i, &discordgo.WebhookParams{
		Content:         content,
		AllowedMentions: &discordgo.MessageAllowedMentions{},
	})
}

// --- /access-log: 接続中の部員一覧 ---

func (b *bot) handleAccessLog(s *discordgo.Session, i *discordgo.InteractionCreate) {
	deferEphemeral(s, i)
	connected, err := accessLogData(b.db)
	if err != nil {
		b.followError(s, i, "アカウントリング DB を読めませんでした: "+err.Error())
		return
	}
	// 連携状況 (username → Discord ID) を取る。Authentik が落ちても username だけは出す
	info := map[string]userInfoEntry{}
	var infoErr error
	if b.cfg.authentikURL != "" && b.cfg.authentikToken != "" {
		if entries, err := b.authentik.userInfo(connected); err == nil {
			info = entries
		} else {
			infoErr = err
		}
	}
	who := func(username string) string {
		// 連携済みなら Discord ID のメンション、未連携なら username をそのまま出す
		if entry, ok := info[username]; ok && entry.discordID != "" {
			return "<@" + entry.discordID + ">"
		}
		return "`" + username + "`"
	}
	lines := make([]string, 0, len(connected))
	for _, username := range connected {
		lines = append(lines, "- "+who(username))
	}
	text := "Wi-Fi に接続している部員はいません。"
	if len(lines) > 0 {
		text = fmt.Sprintf("Wi-Fi に接続中 (%d 名):\n%s", len(lines), strings.Join(lines, "\n"))
	}
	// メンションは表示にだけ使い、通知は飛ばさない
	// Authentik から連携状況を取れなかったときはその旨を出す (メンションが省略される)
	if infoErr != nil {
		text += "\n⚠️ Authentik から連携状況を取得できませんでした: " + errReason(infoErr)
	}
	for _, part := range splitMessage(text, 2000) {
		followEphemeral(s, i, &discordgo.WebhookParams{
			Content:         part,
			AllowedMentions: &discordgo.MessageAllowedMentions{},
		})
	}
}

func splitMessage(text string, maxUnits int) []string {
	if maxUnits <= 0 {
		return []string{text}
	}
	parts := make([]string, 0)
	var part strings.Builder
	units := 0
	for _, r := range text {
		runeUnits := utf16.RuneLen(r)
		if units+runeUnits > maxUnits && part.Len() > 0 {
			parts = append(parts, part.String())
			part.Reset()
			units = 0
		}
		part.WriteRune(r)
		units += runeUnits
	}
	if part.Len() > 0 || len(parts) == 0 {
		parts = append(parts, part.String())
	}
	return parts
}

package main

import (
	"strings"
	"testing"
	"unicode/utf16"
)

func TestSplitMessageRespectsDiscordLimit(t *testing.T) {
	text := strings.Repeat("接続😀", 1200)
	parts := splitMessage(text, 2000)
	if len(parts) < 2 {
		t.Fatalf("splitMessage() returned %d part(s), want multiple", len(parts))
	}
	if strings.Join(parts, "") != text {
		t.Fatal("splitMessage() changed the original text")
	}
	for i, part := range parts {
		if units := len(utf16.Encode([]rune(part))); units > 2000 {
			t.Errorf("part %d has %d UTF-16 code units, want at most 2000", i, units)
		}
	}
}

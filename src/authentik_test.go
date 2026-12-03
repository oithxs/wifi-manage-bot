package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestUsernameForDiscordPreservesLargeUserPK(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/v3/sources/user_connections/oauth/":
			_, _ = w.Write([]byte(`{"results":[{"identifier":"discord-user","user":1234567}]}`))
		case "/api/v3/core/users/1234567/":
			_, _ = w.Write([]byte(`{"username":"alice"}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	client := &authentikClient{baseURL: server.URL, sourceSlug: "discord"}
	username, err := client.usernameForDiscord("discord-user")
	if err != nil {
		t.Fatal(err)
	}
	if username != "alice" {
		t.Fatalf("usernameForDiscord() = %q, want alice", username)
	}
}

func TestWifiPasswordChecksTokenOwnerAndDescription(t *testing.T) {
	tests := []struct {
		name        string
		username    string
		description string
		wantKey     string
	}{
		{name: "matching token", username: "alice", description: "managed", wantKey: "secret"},
		{name: "wrong owner", username: "bob", description: "managed"},
		{name: "wrong description", username: "alice", description: "other"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			viewKeyCalled := false
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				switch r.URL.Path {
				case "/api/v3/core/tokens/":
					_, _ = w.Write([]byte(`{"results":[{"identifier":"wifi-alice","user_obj":{"username":"` +
						tt.username + `"},"description":"` + tt.description + `","expiring":false}],"pagination":{"next":0}}`))
				case "/api/v3/core/tokens/wifi-alice/view_key/":
					viewKeyCalled = true
					_, _ = w.Write([]byte(`{"key":"secret"}`))
				default:
					http.NotFound(w, r)
				}
			}))
			defer server.Close()
			oldClient := httpClient
			httpClient = server.Client()
			defer func() { httpClient = oldClient }()

			client := &authentikClient{
				baseURL:          server.URL,
				tokenPrefix:      "wifi-",
				tokenDescription: "managed",
			}
			got, err := client.wifiPassword("alice")
			if err != nil {
				t.Fatal(err)
			}
			if got != tt.wantKey {
				t.Errorf("wifiPassword() = %q, want %q", got, tt.wantKey)
			}
			if viewKeyCalled != (tt.wantKey != "") {
				t.Errorf("view_key called = %t, want %t", viewKeyCalled, tt.wantKey != "")
			}
		})
	}
}

func TestViewKeyEscapesIdentifierPath(t *testing.T) {
	var escapedPath string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		escapedPath = r.URL.EscapedPath()
		_, _ = w.Write([]byte(`{"key":"secret"}`))
	}))
	defer server.Close()
	oldClient := httpClient
	httpClient = server.Client()
	defer func() { httpClient = oldClient }()

	client := &authentikClient{baseURL: server.URL}
	if _, err := client.viewKey("wifi/a?b"); err != nil {
		t.Fatal(err)
	}
	if escapedPath != "/api/v3/core/tokens/wifi%2Fa%3Fb/view_key/" {
		t.Errorf("escaped path = %q", escapedPath)
	}
}

func TestDecodeJSONMapUsesNumber(t *testing.T) {
	data, err := decodeJSONMap([]byte(`{"pk":1234567}`))
	if err != nil {
		t.Fatal(err)
	}
	if got := data["pk"].(json.Number).String(); got != "1234567" {
		t.Errorf("pk = %q, want 1234567", got)
	}
}

// provision.go の単体テスト。users ファイルの内容は iac の roles/radius の users.j2
// (Ansible の template は trim_blocks で展開する) とバイト単位で一致させる必要が
// あるため、ここで形を固定する
package main

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRenderUsersFile(t *testing.T) {
	got := renderUsersFile(map[string]string{"carol": "pw3", "alice": "pw1", "bob": "pw2"})
	want := usersHeader +
		"alice Cleartext-Password := \"pw1\"\n" +
		"bob Cleartext-Password := \"pw2\"\n" +
		"carol Cleartext-Password := \"pw3\"\n"
	if got != want {
		t.Errorf("renderUsersFile() =\n%q\nwant =\n%q", got, want)
	}
	// iac の users.j2 のヘッダーと同じ文字列で始まる (roles/radius の play が同じ内容を書く)
	if !strings.HasPrefix(got, "# Wi-Fi (PEAP-MSCHAPv2) 用のパスワード。") {
		t.Errorf("renderUsersFile() が users.j2 のヘッダーで始まっていません: %q", got)
	}
}

func TestRenderUsersFileRetainsCollidedMemberLine(t *testing.T) {
	got := renderUsersFileWithRetained(
		map[string]string{"alice": "new-password", "bob": "pw2"},
		map[string]string{"alice": "alice Cleartext-Password := \"old-password\""},
	)
	if !strings.Contains(got, "alice Cleartext-Password := \"old-password\"\n") {
		t.Fatalf("collision entry was not retained: %q", got)
	}
	if strings.Contains(got, "alice Cleartext-Password := \"new-password\"") {
		t.Fatalf("collision entry was overwritten: %q", got)
	}
	if !strings.Contains(got, "bob Cleartext-Password := \"pw2\"\n") {
		t.Fatalf("unaffected member was not updated: %q", got)
	}
}

func TestExistingUserLine(t *testing.T) {
	path := filepath.Join(t.TempDir(), "authorize")
	content := usersHeader + "alice Cleartext-Password := \"pw1\"\nbob Cleartext-Password := \"pw2\"\n"
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	line, found, err := existingUserLine(path, "alice")
	if err != nil || !found || line != `alice Cleartext-Password := "pw1"` {
		t.Fatalf("existingUserLine() = (%q, %t, %v)", line, found, err)
	}
	_, found, err = existingUserLine(path, "carol")
	if err != nil || found {
		t.Fatalf("missing entry = (found %t, err %v), want not found", found, err)
	}
}

func TestIsTokenIdentifierConflict(t *testing.T) {
	tests := []struct {
		name string
		err  error
		want bool
	}{
		{name: "conflict", err: &apiError{status: http.StatusConflict}, want: true},
		{name: "unique validation", err: &apiError{status: http.StatusBadRequest, body: `{"identifier":["This field must be unique."]}`}, want: true},
		{name: "other bad request", err: &apiError{status: http.StatusBadRequest, body: "invalid token"}, want: false},
		{name: "transport error", err: errors.New("connection failed"), want: false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := isTokenIdentifierConflict(tt.err); got != tt.want {
				t.Errorf("isTokenIdentifierConflict() = %t, want %t", got, tt.want)
			}
		})
	}
}

func TestReconcileKeepsExistingEntryOnIdentifierCollision(t *testing.T) {
	usersFile := filepath.Join(t.TempDir(), "authorize")
	oldLine := `alice Cleartext-Password := "existing-password"`
	if err := os.WriteFile(usersFile, []byte(usersHeader+oldLine+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/api/v3/core/users/":
			_, _ = w.Write([]byte(`{"results":[{"pk":1,"username":"alice"},{"pk":2,"username":"bob"}],"pagination":{"next":0}}`))
		case r.Method == http.MethodGet && r.URL.Path == "/api/v3/core/tokens/":
			_, _ = w.Write([]byte(`{"results":[],"pagination":{"next":0}}`))
		case r.Method == http.MethodPost && r.URL.Path == "/api/v3/core/tokens/":
			var body struct {
				Identifier string `json:"identifier"`
			}
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				t.Error(err)
				http.Error(w, "invalid body", http.StatusBadRequest)
				return
			}
			if body.Identifier == "wifi-alice" {
				http.Error(w, `{"identifier":["This field must be unique."]}`, http.StatusConflict)
				return
			}
			w.WriteHeader(http.StatusCreated)
		case r.Method == http.MethodPost && r.URL.Path == "/api/v3/core/tokens/wifi-bob/set_key/":
			w.WriteHeader(http.StatusNoContent)
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	oldClient := httpClient
	httpClient = server.Client()
	defer func() { httpClient = oldClient }()

	cfg := &config{
		usersFile:        usersFile,
		freeradGID:       os.Getgid(),
		memberGroup:      "members",
		tokenPrefix:      "wifi-",
		tokenDescription: "managed",
	}
	client := &authentikClient{
		baseURL:          server.URL,
		tokenPrefix:      cfg.tokenPrefix,
		tokenDescription: cfg.tokenDescription,
	}
	if err := newProvisioner(cfg, client).reconcile(); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(usersFile)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(got), oldLine+"\n") {
		t.Errorf("existing collision row was not retained:\n%s", got)
	}
	if !strings.Contains(string(got), "bob Cleartext-Password := \"") {
		t.Errorf("unaffected member's new row was not written:\n%s", got)
	}
}

func TestReconcileReplacesTokenAfterUsernameChange(t *testing.T) {
	usersFile := filepath.Join(t.TempDir(), "authorize")
	if err := os.WriteFile(usersFile, []byte(usersHeader+`alice Cleartext-Password := "old-password"`+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	createdNewToken := false
	deletedOldToken := false
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/api/v3/core/users/":
			_, _ = w.Write([]byte(`{"results":[{"pk":1,"username":"alice"}],"pagination":{"next":0}}`))
		case r.Method == http.MethodGet && r.URL.Path == "/api/v3/core/tokens/":
			_, _ = w.Write([]byte(`{"results":[{"identifier":"wifi-old-name","description":"managed","user_obj":{"username":"alice"}}],"pagination":{"next":0}}`))
		case r.Method == http.MethodPost && r.URL.Path == "/api/v3/core/tokens/":
			createdNewToken = true
			w.WriteHeader(http.StatusCreated)
		case r.Method == http.MethodPost && r.URL.Path == "/api/v3/core/tokens/wifi-alice/set_key/":
			w.WriteHeader(http.StatusNoContent)
		case r.Method == http.MethodDelete && r.URL.Path == "/api/v3/core/tokens/wifi-old-name/":
			deletedOldToken = true
			w.WriteHeader(http.StatusNoContent)
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	oldClient := httpClient
	httpClient = server.Client()
	defer func() { httpClient = oldClient }()

	cfg := &config{
		usersFile:        usersFile,
		freeradGID:       os.Getgid(),
		memberGroup:      "members",
		tokenPrefix:      "wifi-",
		tokenDescription: "managed",
	}
	client := &authentikClient{
		baseURL:          server.URL,
		tokenPrefix:      cfg.tokenPrefix,
		tokenDescription: cfg.tokenDescription,
	}
	if err := newProvisioner(cfg, client).reconcile(); err != nil {
		t.Fatal(err)
	}
	if !createdNewToken || !deletedOldToken {
		t.Errorf("new token created = %t, old token deleted = %t; want both true", createdNewToken, deletedOldToken)
	}
	got, err := os.ReadFile(usersFile)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(got), "old-password") || !strings.Contains(string(got), "alice Cleartext-Password := \"") {
		t.Errorf("users file was not updated for the renamed user:\n%s", got)
	}
}

// パスワードは users ファイルに書いても壊れない文字だけで作る
// (roles/radius の play の ascii_letters,digits と同じ)
func TestGeneratePassword(t *testing.T) {
	seen := make(map[string]bool)
	for range 100 {
		password, err := generatePassword()
		if err != nil {
			t.Fatal(err)
		}
		if len(password) != passwordLength {
			t.Fatalf("password length = %d, want %d", len(password), passwordLength)
		}
		for _, c := range password {
			if !strings.ContainsRune(passwordChars, c) {
				t.Fatalf("password %q has a character outside the allowed set", password)
			}
		}
		seen[password] = true
	}
	if len(seen) < 2 {
		t.Fatal("generated passwords are not random")
	}
}

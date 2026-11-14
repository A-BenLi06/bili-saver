package app

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"bili-saver/internal/config"
)

func journeyHTTP(t *testing.T, a *App) (*httptest.Server, *http.Client) {
	t.Helper()
	srv := httptest.NewServer(a.HTTPHandler())
	t.Cleanup(srv.Close)
	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatal(err)
	}
	client := &http.Client{Jar: jar, Timeout: 10 * time.Second}
	body, err := os.ReadFile(filepath.Join(a.Cfg.View().DataDir, "credentials.json"))
	if err != nil {
		t.Fatal(err)
	}
	var credentials struct {
		Password string `json:"console_bootstrap_password"`
	}
	if err := json.Unmarshal(body, &credentials); err != nil || credentials.Password == "" {
		t.Fatal("fixture bootstrap unavailable", err)
	}
	body, err = json.Marshal(map[string]string{"username": "admin", "password": credentials.Password})
	if err != nil {
		t.Fatal(err)
	}
	resp, err := client.Post(srv.URL+"/api/v1/auth/login", "application/json", bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatal("fixture login failed", resp.StatusCode)
	}
	if _, err := io.Copy(io.Discard, resp.Body); err != nil {
		t.Fatal(err)
	}
	return srv, client
}

func TestSettingsReopenJourney(t *testing.T) {
	cfg := config.Defaults()
	cfg.DataDir = t.TempDir()
	cfg.Listen = "127.0.0.1:0"
	cfg.Teriteri.Enabled = false
	cfg.Normalize()
	startup := filepath.Join(t.TempDir(), "startup.yaml")
	if err := config.SaveConfigFile(startup, cfg); err != nil {
		t.Fatal(err)
	}
	before, err := os.ReadFile(startup)
	if err != nil {
		t.Fatal(err)
	}
	a, err := New(cfg, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { a.Close() })
	srv, client := journeyHTTP(t, a)
	current, err := client.Get(srv.URL + "/api/v1/config")
	if err != nil {
		t.Fatal(err)
	}
	var revision struct {
		Value int64 `json:"settings_revision"`
	}
	if err := json.NewDecoder(current.Body).Decode(&revision); err != nil || current.StatusCode != 200 {
		t.Fatal("settings revision unavailable", err)
	}
	current.Body.Close()
	req, err := http.NewRequest("PATCH", srv.URL+"/api/v1/config", bytes.NewBufferString(`{"auto_download":false,"concurrency":3}`))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("If-Match", strconv.FormatInt(revision.Value, 10))
	resp, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusOK {
		t.Fatal("settings save failed", resp.StatusCode)
	}
	io.Copy(io.Discard, resp.Body)
	resp.Body.Close()
	if a.Cfg.View().Download.Concurrency != 3 || a.Cfg.View().Download.AutoDownload || a.Cfg.EffectiveStartup()["concurrency"] != 2 {
		t.Fatal("desired/effective startup state incorrect")
	}
	if len(a.Cfg.RestartRequired()) != 1 || a.Cfg.RestartRequired()[0] != "download.concurrency" {
		t.Fatal("missing accurate restart notice", a.Cfg.RestartRequired())
	}
	srv.Close()
	if err := a.Close(); err != nil {
		t.Fatal(err)
	}
	next, err := config.LoadSnapshot(startup)
	if err != nil {
		t.Fatal(err)
	}
	reopened, err := New(next, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { reopened.Close() })
	srv, client = journeyHTTP(t, reopened)
	resp, err = client.Get(srv.URL + "/api/v1/config")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var payload struct {
		AutoDownload bool     `json:"auto_download"`
		Concurrency  int      `json:"concurrency"`
		Pending      []string `json:"pending_restart"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil || resp.StatusCode != 200 {
		t.Fatal("reopened settings unavailable", err)
	}
	if payload.AutoDownload || payload.Concurrency != 3 || len(payload.Pending) != 0 || reopened.Cfg.EffectiveStartup()["concurrency"] != 3 {
		t.Fatal("reopened behavior differs from saved settings", payload)
	}
	after, err := os.ReadFile(startup)
	if err != nil || !bytes.Equal(before, after) {
		t.Fatal("runtime save rewrote startup YAML", err)
	}
}

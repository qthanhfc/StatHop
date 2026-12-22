package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"syncvoice/internal/overview"
	"syncvoice/internal/winuser"
)

func TestAdditionalAISettingsNeverReturnOrReuseKeyForADifferentEndpoint(t *testing.T) {
	const key = "fixture-private-key"
	form := additionalAIForm{Name: "My AI", Kind: overview.AISourceAPI, Source: "https://usage.test/usage", Token: key}
	config, err := additionalAIFromForm(additionalAIConfig{ID: 1}, form)
	if err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(t.TempDir(), "providers.json")
	if err := writeOverviewJSON(file, []additionalAIConfig{config}); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(file)
	if err != nil || bytes.Contains(data, []byte(key)) {
		t.Fatal("settings exposed the API key")
	}
	d := new(desktop)
	d.dashboard.overview.additionalAI = loadAdditionalAI(file)
	if len(d.dashboard.overview.additionalAI) != 1 {
		t.Fatal("saved configuration did not load")
	}
	loaded := d.dashboard.overview.additionalAI[0].config
	secret, err := winuser.Unprotect(loaded.Secret)
	if err != nil || string(secret) != key {
		t.Fatal("saved key did not restore")
	}
	views := d.additionalAIViews(time.Now())
	encoded, err := json.Marshal(views)
	if err != nil || !views[0].HasToken || bytes.Contains(encoded, []byte(key)) || bytes.Contains(encoded, []byte("protectedKey")) {
		t.Fatal("Studio view should only indicate whether there is a saved key")
	}
	form.Token = ""
	retained, err := additionalAIFromForm(loaded, form)
	if err != nil || !bytes.Equal(retained.Secret, loaded.Secret) {
		t.Fatal("editing an unchanged endpoint should retain its key")
	}
	form.Source = "https://other.test/usage"
	changed, err := additionalAIFromForm(loaded, form)
	if err != nil || len(changed.Secret) != 0 {
		t.Fatal("the previous key must never follow an edited endpoint")
	}
}

package website

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func TestNormalizeWebsiteSettings(t *testing.T) {
	got, err := NormalizeWebsiteSettings([]byte(`{"allowed_origins":["https://b.example.test","https://a.example.test"]}`), false)
	if err != nil {
		t.Fatal(err)
	}
	var settings WebsiteSettings
	if err := json.Unmarshal(got, &settings); err != nil {
		t.Fatal(err)
	}
	if len(settings.AllowedOrigins) != 2 || settings.AllowedOrigins[0] != "https://a.example.test" || settings.AllowedOrigins[1] != "https://b.example.test" {
		t.Fatalf("normalized origins = %#v", settings.AllowedOrigins)
	}
	if settings.Widget == nil || settings.Widget.LauncherLabel != "Chat" || settings.Widget.Title != "Chat with us" || settings.Widget.Color != "#2563eb" || settings.Widget.SecondaryColor != "#0f8278" || settings.Widget.Roundness != "rounded" || settings.Widget.SendIcon != "arrow-up" {
		t.Fatalf("default widget appearance = %#v", settings.Widget)
	}
	custom, err := NormalizeWebsiteSettings([]byte(`{"allowed_origins":["https://shop.example.test"],"widget":{"launcher_label":" Ask us ","title":" Support ","greeting":" Welcome!\r\nHow can we help? ","color":"#AABBCC","secondary_color":"#D97706","roundness":"soft","send_icon":"paper-plane"}}`), false)
	if err != nil {
		t.Fatalf("valid widget settings rejected: %v", err)
	}
	if err := json.Unmarshal(custom, &settings); err != nil || settings.Widget == nil || settings.Widget.LauncherLabel != "Ask us" || settings.Widget.Greeting != "Welcome!\nHow can we help?" || settings.Widget.Color != "#aabbcc" || settings.Widget.SecondaryColor != "#d97706" || settings.Widget.Roundness != "soft" || settings.Widget.SendIcon != "paper-plane" {
		t.Fatalf("custom widget appearance = %#v, err = %v", settings.Widget, err)
	}
	if _, err := NormalizeWebsiteSettings([]byte(`{"allowed_origins":["http://localhost:3000"]}`), false); err == nil {
		t.Fatal("production settings accepted local HTTP")
	}
	if _, err := NormalizeWebsiteSettings([]byte(`{"allowed_origins":["http://localhost:3000"]}`), true); err != nil {
		t.Fatalf("development settings rejected local HTTP: %v", err)
	}
	for _, raw := range []string{
		`{"allowed_origins":["https://example.test/path"]}`,
		`{"allowed_origins":["https://user@example.test"]}`,
		`{"allowed_origins":["https://*.example.test"]}`,
		`{"allowed_origins":["null"]}`,
		`{"allowed_origins":["https://example.test"]} {}`,
		`{"allowed_origins":["https://example.test"],"other":true}`,
		`{"allowed_origins":["https://example.test"],"widget":{"color":"red"}}`,
		`{"allowed_origins":["https://example.test"],"widget":{"secondary_color":"red"}}`,
		`{"allowed_origins":["https://example.test"],"widget":{"roundness":"pill"}}`,
		`{"allowed_origins":["https://example.test"],"widget":{"send_icon":"rocket"}}`,
		`{"allowed_origins":["https://example.test"],"widget":{"title":"bad\u0000title"}}`,
		`{"allowed_origins":["https://example.test"],"widget":{"greeting":"bad\u0001greeting"}}`,
	} {
		if _, err := NormalizeWebsiteSettings([]byte(raw), false); err == nil {
			t.Errorf("accepted invalid website settings %s", raw)
		}
	}
}

func TestWebsiteMessageBoundsAndCursor(t *testing.T) {
	if validWebsiteBody("  \n ") || validWebsiteBody(strings.Repeat("a", WebsiteMaxMessageBytes+1)) || validWebsiteBody("bad\x00body") {
		t.Fatal("website body validation accepted blank, oversized, or NUL content")
	}
	if !validWebsiteBody("A bounded visitor message") {
		t.Fatal("website body validation rejected ordinary text")
	}
	at := time.Date(2026, 10, 15, 8, 30, 45, 123456789, time.UTC)
	id := "018f1000-0000-7000-8000-000000000001"
	cursor := encodeWebsiteCursor(at, id)
	gotAt, gotID, err := decodeWebsiteCursor(cursor)
	if err != nil || !gotAt.Equal(at) || gotID != id {
		t.Fatalf("cursor round trip = (%s,%s,%v)", gotAt, gotID, err)
	}
	if _, _, err := decodeWebsiteCursor("not-a-cursor"); err == nil {
		t.Fatal("accepted malformed website cursor")
	}
}

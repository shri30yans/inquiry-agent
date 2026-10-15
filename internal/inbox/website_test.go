package inbox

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

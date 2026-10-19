package website

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/url"
	"sort"
	"strings"
	"time"
	"unicode/utf8"
)

const (
	websiteProvider          = "website_api"
	websiteSessionLifetime   = 180 * 24 * time.Hour
	websiteMaxActiveSessions = 10_000
	WebsiteMaxMessageBytes   = 16 * 1024
	websiteMessageMaxRunes   = 20_000
	websiteDefaultPageSize   = 50
	websiteMaxPageSize       = 100
)

var (
	ErrWebsiteSessionInvalid  = errors.New("website: website session is invalid or expired")
	ErrWebsiteOriginDenied    = errors.New("website: website origin is not allowed")
	ErrWebsiteMessageConflict = errors.New("website: website request id is already bound to a different message")
	ErrWebsiteInvalidMessage  = errors.New("website: website message is invalid")
	ErrWebsiteInvalidCursor   = errors.New("website: website message cursor is invalid")
	ErrWebsiteSessionLimit    = errors.New("website: website channel has reached its active visitor session limit")
	ErrWebsiteWidgetConfig    = errors.New("website: website channel has no valid hosted widget configuration")
)

type WebsiteSettings struct {
	AllowedOrigins []string               `json:"allowed_origins"`
	Widget         *WebsiteWidgetSettings `json:"widget,omitempty"`
	ContactCapture string                 `json:"contact_capture"`
	ContactFields  []WebsiteContactField  `json:"contact_fields,omitempty"`
}

type WebsiteContactField struct {
	Name     string `json:"name"`
	Label    string `json:"label"`
	Required bool   `json:"required"`
}

// WebsiteWidgetSettings contains safe, editor-backed presentation options for
// the hosted widget. Arbitrary CSS stays out of channel settings so a style
// override cannot hide controls or interfere with the customer's page.
type WebsiteWidgetSettings struct {
	LauncherLabel  string `json:"launcher_label"`
	Title          string `json:"title"`
	Greeting       string `json:"greeting"`
	Color          string `json:"color"`
	SecondaryColor string `json:"secondary_color"`
	Roundness      string `json:"roundness"`
	SendIcon       string `json:"send_icon"`
}

// WebsiteWidgetConfig is the channel-owned public widget configuration.
type WebsiteWidgetConfig struct {
	WebsiteWidgetSettings
	ContactCapture string                `json:"contact_capture"`
	ContactFields  []WebsiteContactField `json:"contact_fields,omitempty"`
}

var defaultWebsiteWidgetSettings = WebsiteWidgetSettings{
	LauncherLabel:  "Chat",
	Title:          "Chat with us",
	Greeting:       "Hi there! How can we help?",
	Color:          "#2563eb",
	SecondaryColor: "#0f8278",
	Roundness:      "rounded",
	SendIcon:       "arrow-up",
}

// NormalizeWebsiteSettings validates and canonicalizes the public website
// origins configured for a channel. Local HTTP is only enabled by an explicit
// development-mode caller.
func NormalizeWebsiteSettings(raw []byte, allowLocalHTTP bool) ([]byte, error) {
	var settings WebsiteSettings
	decoder := json.NewDecoder(strings.NewReader(string(raw)))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&settings); err != nil {
		return nil, fmt.Errorf("website: decode website settings: %w", err)
	}
	if err := decoder.Decode(new(any)); !errors.Is(err, io.EOF) {
		return nil, errors.New("website: website settings must contain exactly one JSON object")
	}
	if len(settings.AllowedOrigins) < 1 || len(settings.AllowedOrigins) > 20 {
		return nil, errors.New("website: website channel needs between 1 and 20 allowed origins")
	}
	if settings.ContactCapture == "" {
		settings.ContactCapture = "when_needed"
	}
	if settings.ContactCapture != "when_needed" && settings.ContactCapture != "before_chat" {
		return nil, errors.New("website: contact_capture must be when_needed or before_chat")
	}
	if err := normalizeWebsiteContactFields(&settings); err != nil {
		return nil, err
	}
	if settings.Widget == nil {
		settings.Widget = &WebsiteWidgetSettings{}
	}
	if err := normalizeWebsiteWidgetSettings(settings.Widget); err != nil {
		return nil, err
	}
	seen := make(map[string]struct{}, len(settings.AllowedOrigins))
	origins := make([]string, 0, len(settings.AllowedOrigins))
	for _, configured := range settings.AllowedOrigins {
		origin, err := normalizeWebsiteOrigin(configured, allowLocalHTTP)
		if err != nil {
			return nil, err
		}
		if _, ok := seen[origin]; ok {
			return nil, errors.New("website: website allowed origins must be unique")
		}
		seen[origin] = struct{}{}
		origins = append(origins, origin)
	}
	sort.Strings(origins)
	settings.AllowedOrigins = origins
	encoded, err := json.Marshal(settings)
	if err != nil {
		return nil, fmt.Errorf("website: encode website settings: %w", err)
	}
	return encoded, nil
}

func normalizeWebsiteContactFields(settings *WebsiteSettings) error {
	if settings.ContactCapture == "when_needed" {
		if len(settings.ContactFields) != 0 {
			return errors.New("website: contact_fields are only available with before_chat")
		}
		return nil
	}
	if len(settings.ContactFields) == 0 || len(settings.ContactFields) > 3 {
		return errors.New("website: before_chat needs one to three contact_fields")
	}
	seen := map[string]bool{}
	hasReachability := false
	for i := range settings.ContactFields {
		field := &settings.ContactFields[i]
		field.Name = strings.TrimSpace(field.Name)
		field.Label = strings.TrimSpace(field.Label)
		if field.Name != "email" && field.Name != "phone" && field.Name != "name" || seen[field.Name] {
			return errors.New("website: contact_fields must use distinct email, phone, or name fields")
		}
		if field.Label == "" || utf8.RuneCountInString(field.Label) > 60 {
			return errors.New("website: contact field labels must be between 1 and 60 characters")
		}
		seen[field.Name] = true
		hasReachability = hasReachability || field.Name == "email" || field.Name == "phone"
	}
	if !hasReachability {
		return errors.New("website: before_chat needs an email or phone contact field")
	}
	return nil
}

func normalizeWebsiteWidgetSettings(settings *WebsiteWidgetSettings) error {
	settings.LauncherLabel = strings.TrimSpace(settings.LauncherLabel)
	settings.Title = strings.TrimSpace(settings.Title)
	settings.Greeting = strings.TrimSpace(strings.ReplaceAll(strings.ReplaceAll(settings.Greeting, "\r\n", "\n"), "\r", "\n"))
	settings.Color = strings.ToLower(strings.TrimSpace(settings.Color))
	settings.SecondaryColor = strings.ToLower(strings.TrimSpace(settings.SecondaryColor))
	if settings.LauncherLabel == "" {
		settings.LauncherLabel = defaultWebsiteWidgetSettings.LauncherLabel
	}
	if settings.Title == "" {
		settings.Title = defaultWebsiteWidgetSettings.Title
	}
	if settings.Greeting == "" {
		settings.Greeting = defaultWebsiteWidgetSettings.Greeting
	}
	if settings.Color == "" {
		settings.Color = defaultWebsiteWidgetSettings.Color
	}
	if settings.SecondaryColor == "" {
		settings.SecondaryColor = defaultWebsiteWidgetSettings.SecondaryColor
	}
	if settings.Roundness == "" {
		settings.Roundness = defaultWebsiteWidgetSettings.Roundness
	}
	if settings.SendIcon == "" {
		settings.SendIcon = defaultWebsiteWidgetSettings.SendIcon
	}
	for _, field := range []struct {
		name          string
		value         string
		limit         int
		allowNewlines bool
	}{
		{name: "launcher label", value: settings.LauncherLabel, limit: 32},
		{name: "title", value: settings.Title, limit: 60},
		{name: "greeting", value: settings.Greeting, limit: 280, allowNewlines: true},
	} {
		if utf8.RuneCountInString(field.value) > field.limit || strings.ContainsFunc(field.value, func(r rune) bool {
			return (r < 0x20 && !(field.allowNewlines && r == '\n')) || r == 0x7f
		}) {
			return fmt.Errorf("website: website widget %s must be at most %d characters without control characters", field.name, field.limit)
		}
	}
	for _, color := range []struct{ name, value string }{
		{name: "primary color", value: settings.Color},
		{name: "secondary color", value: settings.SecondaryColor},
	} {
		if len(color.value) != 7 || color.value[0] != '#' {
			return fmt.Errorf("website: website widget %s must be a six-digit hex value", color.name)
		}
		for _, r := range color.value[1:] {
			if !(r >= '0' && r <= '9' || r >= 'a' && r <= 'f') {
				return fmt.Errorf("website: website widget %s must be a six-digit hex value", color.name)
			}
		}
	}
	if settings.Roundness != "rounded" && settings.Roundness != "soft" && settings.Roundness != "square" {
		return errors.New("website: website widget roundness must be rounded, soft or square")
	}
	if settings.SendIcon != "arrow-up" && settings.SendIcon != "paper-plane" && settings.SendIcon != "arrow-right" {
		return errors.New("website: website widget send icon is unsupported")
	}
	return nil
}

func normalizeWebsiteOrigin(raw string, allowLocalHTTP bool) (string, error) {
	if raw == "" || strings.TrimSpace(raw) != raw || strings.ContainsAny(raw, "*\\\x00") || strings.EqualFold(raw, "null") {
		return "", errors.New("website: website origin must be an exact HTTP(S) origin")
	}
	parsed, err := url.Parse(raw)
	if err != nil || parsed.Opaque != "" || parsed.User != nil || parsed.RawQuery != "" || parsed.ForceQuery || parsed.Fragment != "" || parsed.Path != "" || parsed.RawPath != "" || parsed.Host == "" {
		return "", errors.New("website: website origin must not include credentials, path, query, or fragment")
	}
	scheme := strings.ToLower(parsed.Scheme)
	if scheme != "https" && !(scheme == "http" && allowLocalHTTP && isLocalWebsiteHost(parsed.Hostname())) {
		return "", errors.New("website: website origins must use HTTPS (HTTP is limited to local development)")
	}
	host := parsed.Hostname()
	if host == "" || strings.Contains(host, "*") || host != strings.ToLower(host) {
		return "", errors.New("website: website origin has an invalid host")
	}
	if port := parsed.Port(); port != "" {
		for _, r := range port {
			if r < '0' || r > '9' {
				return "", errors.New("website: website origin has an invalid port")
			}
		}
	}
	canonical := scheme + "://" + strings.ToLower(parsed.Host)
	if canonical != raw {
		return "", errors.New("website: website origin must use its canonical origin spelling")
	}
	return canonical, nil
}

func isLocalWebsiteHost(host string) bool {
	return strings.EqualFold(host, "localhost") || strings.HasSuffix(strings.ToLower(host), ".localhost") || host == "127.0.0.1" || host == "::1"
}

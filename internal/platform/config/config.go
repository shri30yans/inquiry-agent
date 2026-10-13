// Package config loads and validates process configuration from the environment.
//
// Ownership: how configuration is read, defaulted and validated. It owns no
// business rules; feature flags are deliberately absent here because they would
// become a home for unfinished work (see docs/decisions).
//
// Values that hold secrets (DATABASE_URL, OPENAI_API_KEY, Auth.SessionKey,
// EncryptionKey) are never formatted into an error string: a failure names the
// variable and the reason. A process that wants to log its configuration at
// startup must select non-secret fields explicitly.
package config

import (
	"encoding/base64"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/joho/godotenv"
)

// Mode is the deployment environment.
type Mode string

const (
	ModeDevelopment Mode = "development"
	ModeStaging     Mode = "staging"
	ModeProduction  Mode = "production"
)

// AuthMode selects how HTTP requests are authenticated.
type AuthMode string

const (
	// AuthModeApp uses credentials stored by this application (argon2id).
	AuthModeApp AuthMode = "app"
	// AuthModeSupabase verifies Supabase-issued JWT bearer tokens.
	AuthModeSupabase AuthMode = "supabase"
)

// Config is the validated view of one process's environment.
type Config struct {
	Mode     Mode
	HTTPAddr string
	BaseURL  string
	LogLevel string

	// EncryptionKey is the base64 text of the credential-encryption key. It is
	// read once here rather than re-queried from the environment, so a process
	// cannot get two different answers across its lifetime. Use
	// RequireEncryptionKey to get bytes.
	EncryptionKey string

	DB       DB
	LLM      LLM
	Mail     Mail
	Files    Files
	Web      Web
	WhatsApp WhatsApp
	Auth     Auth
}

// DB holds Postgres connection settings.
type DB struct {
	URL       string
	TestURL   string
	MaxConns  int32
	Statement time.Duration
}

// LLM holds model-runtime limits. Timeouts and bounds are mandatory: an
// unbounded model call is a stuck worker.
type LLM struct {
	APIKey          string
	BaseURL         string
	Model           string
	Timeout         time.Duration
	MaxInputTokens  int
	MaxOutputTokens int
}

// Mail holds email synchronization bounds.
type Mail struct {
	PollInterval       time.Duration
	MaxSyncBatch       int
	MaxMessageBytes    int64
	MaxAttachmentBytes int64
	DialTimeout        time.Duration
	SendTimeout        time.Duration
	ReadTimeout        time.Duration
}

type Files struct {
	Root string
}

// Web locates the compiled browser frontend served by the API process.
type Web struct {
	DistDir string
}

// WhatsApp contains the Meta webhook credentials shared by the business app.
// They are injected into the HTTP boundary and are never logged.
type WhatsApp struct {
	AppSecret   string
	VerifyToken string
}

// Auth holds authentication settings.
type Auth struct {
	Mode        AuthMode
	SessionKey  string
	SessionTTL  time.Duration
	SupabaseURL string
	SupabaseJWT string
}

// placeholderMarkers are values that must never reach a running non-dev process.
var placeholderMarkers = []string{"YOUR_", "CHANGEME", "CHANGE_ME", "placeholder", "sk-xxx", "TODO"}

// loader collects every configuration problem in one pass, so a single run
// tells the operator about all of them instead of one per restart.
type loader struct{ problems []string }

// Load reads configuration from the environment, seeding variables from an env
// file first when it exists (APP_ENV_FILE, default .env). A missing file is not
// an error: deployments inject variables directly.
func Load() (Config, error) {
	envFile := orDefault("APP_ENV_FILE", ".env")
	if _, err := os.Stat(envFile); err == nil {
		if err := godotenv.Load(envFile); err != nil {
			return Config{}, fmt.Errorf("config: parse %s: %w", envFile, err)
		}
	}

	var l loader
	cfg := l.read()
	l.validate(cfg)
	if len(l.problems) > 0 {
		return Config{}, fmt.Errorf("config: invalid environment:\n  - %s", strings.Join(l.problems, "\n  - "))
	}
	return cfg, nil
}

func (l *loader) read() Config {
	cfg := Config{
		Mode:          Mode(strings.ToLower(orDefault("APP_ENV", string(ModeDevelopment)))),
		HTTPAddr:      orDefault("APP_HTTP_ADDR", ":8080"),
		BaseURL:       strings.TrimRight(orDefault("APP_BASE_URL", "http://localhost:8080"), "/"),
		LogLevel:      strings.ToLower(orDefault("LOG_LEVEL", "info")),
		EncryptionKey: strings.TrimSpace(os.Getenv("APP_ENCRYPTION_KEY")),
	}

	cfg.DB = DB{
		URL:       strings.TrimSpace(os.Getenv("DATABASE_URL")),
		TestURL:   strings.TrimSpace(os.Getenv("TEST_DATABASE_URL")),
		MaxConns:  int32(l.int("DATABASE_MAX_CONNS", 10)),
		Statement: time.Duration(l.int("DATABASE_STATEMENT_TIMEOUT_MS", 15000)) * time.Millisecond,
	}

	cfg.LLM = LLM{
		APIKey:          strings.TrimSpace(os.Getenv("OPENAI_API_KEY")),
		BaseURL:         strings.TrimRight(orDefault("OPENAI_BASE_URL", "https://api.openai.com/v1"), "/"),
		Model:           orDefault("OPENAI_MODEL", "gpt-4o-mini"),
		Timeout:         time.Duration(l.int("LLM_TIMEOUT_SECONDS", 45)) * time.Second,
		MaxInputTokens:  l.int("LLM_MAX_INPUT_TOKENS", 8000),
		MaxOutputTokens: l.int("LLM_MAX_OUTPUT_TOKENS", 1500),
	}

	cfg.Mail = Mail{
		PollInterval:       time.Duration(l.int("EMAIL_POLL_INTERVAL_SECONDS", 45)) * time.Second,
		MaxSyncBatch:       l.int("EMAIL_MAX_SYNC_BATCH", 50),
		MaxMessageBytes:    int64(l.int("EMAIL_MAX_MESSAGE_BYTES", 10485760)),
		MaxAttachmentBytes: int64(l.int("EMAIL_MAX_ATTACHMENT_BYTES", 10485760)),
		DialTimeout:        time.Duration(l.int("EMAIL_DIAL_TIMEOUT_SECONDS", 30)) * time.Second,
		SendTimeout:        time.Duration(l.int("EMAIL_SEND_TIMEOUT_SECONDS", 30)) * time.Second,
		ReadTimeout:        time.Duration(l.int("EMAIL_READ_TIMEOUT_SECONDS", 120)) * time.Second,
	}
	cfg.Files = Files{Root: strings.TrimSpace(orDefault("FILE_STORAGE_ROOT", ".data/attachments"))}
	cfg.Web = Web{DistDir: strings.TrimSpace(orDefault("WEB_DIST_DIR", "apps/web/dist"))}

	cfg.WhatsApp = WhatsApp{
		AppSecret:   strings.TrimSpace(os.Getenv("WHATSAPP_APP_SECRET")),
		VerifyToken: strings.TrimSpace(os.Getenv("WHATSAPP_WEBHOOK_VERIFY_TOKEN")),
	}

	cfg.Auth = Auth{
		Mode:        AuthMode(strings.ToLower(orDefault("AUTH_MODE", string(AuthModeApp)))),
		SessionKey:  strings.TrimSpace(os.Getenv("SESSION_SIGNING_KEY")),
		SessionTTL:  time.Duration(l.int("SESSION_TTL_MINUTES", 720)) * time.Minute,
		SupabaseURL: strings.TrimRight(strings.TrimSpace(os.Getenv("SUPABASE_URL")), "/"),
		SupabaseJWT: strings.TrimSpace(os.Getenv("SUPABASE_JWT_SECRET")),
	}

	return cfg
}

// int reads an integer variable. A malformed value is reported, not panicked:
// an operator who writes EMAIL_MAX_SYNC_BATCH=abc needs a message listing every
// mistake, not a crash that hides the rest.
func (l *loader) int(key string, def int) int {
	raw := strings.TrimSpace(os.Getenv(key))
	if raw == "" {
		return def
	}
	v, err := strconv.Atoi(raw)
	if err != nil {
		l.problems = append(l.problems, fmt.Sprintf("%s=%q is not an integer", key, raw))
		return def
	}
	return v
}

func (l *loader) validate(cfg Config) {
	switch cfg.Mode {
	case ModeDevelopment, ModeStaging, ModeProduction:
	default:
		l.problems = append(l.problems, fmt.Sprintf("APP_ENV %q must be development, staging or production", cfg.Mode))
	}

	if cfg.DB.URL == "" {
		l.problems = append(l.problems, "DATABASE_URL is required")
	} else if looksPlaceholder(cfg.DB.URL) {
		// .env.example ships a placeholder user here. Catching it at boot gives
		// one clear message instead of a connection failure naming a database
		// user called "YOUR_PG_USER".
		l.problems = append(l.problems, "DATABASE_URL still contains a placeholder value")
	}
	if cfg.DB.MaxConns <= 0 || cfg.DB.MaxConns > 200 {
		l.problems = append(l.problems, "DATABASE_MAX_CONNS must be between 1 and 200")
	}

	switch cfg.Auth.Mode {
	case AuthModeApp:
		if len(cfg.Auth.SessionKey) < 32 {
			l.problems = append(l.problems, "SESSION_SIGNING_KEY must be at least 32 characters")
		}
	case AuthModeSupabase:
		if cfg.Auth.SupabaseURL == "" || cfg.Auth.SupabaseJWT == "" {
			l.problems = append(l.problems, "AUTH_MODE=supabase requires SUPABASE_URL and SUPABASE_JWT_SECRET")
		}
	default:
		l.problems = append(l.problems, fmt.Sprintf("AUTH_MODE %q must be app or supabase", cfg.Auth.Mode))
	}

	if cfg.LLM.Timeout <= 0 || cfg.LLM.Timeout > 5*time.Minute {
		l.problems = append(l.problems, "LLM_TIMEOUT_SECONDS must be between 1 and 300")
	}
	if cfg.LLM.MaxInputTokens < 256 || cfg.LLM.MaxInputTokens > 100000 {
		l.problems = append(l.problems, "LLM_MAX_INPUT_TOKENS must be between 256 and 100000")
	}
	if cfg.LLM.MaxOutputTokens < 64 || cfg.LLM.MaxOutputTokens > 8000 {
		l.problems = append(l.problems, "LLM_MAX_OUTPUT_TOKENS must be between 64 and 8000")
	}
	if cfg.Mail.PollInterval < 5*time.Second {
		l.problems = append(l.problems, "EMAIL_POLL_INTERVAL_SECONDS must be at least 5 to avoid hammering providers")
	}
	if cfg.Mail.MaxSyncBatch <= 0 || cfg.Mail.MaxSyncBatch > 1000 {
		l.problems = append(l.problems, "EMAIL_MAX_SYNC_BATCH must be between 1 and 1000")
	}
	if cfg.Mail.MaxAttachmentBytes <= 0 || cfg.Mail.MaxAttachmentBytes > 100<<20 {
		l.problems = append(l.problems, "EMAIL_MAX_ATTACHMENT_BYTES must be between 1 byte and 100 MiB")
	}
	if cfg.Mail.MaxMessageBytes <= 0 || cfg.Mail.MaxMessageBytes > 250<<20 {
		l.problems = append(l.problems, "EMAIL_MAX_MESSAGE_BYTES must be between 1 byte and 250 MiB")
	}
	if cfg.Files.Root == "" {
		l.problems = append(l.problems, "FILE_STORAGE_ROOT is required")
	} else if cfg.Mode != ModeDevelopment && !filepath.IsAbs(cfg.Files.Root) {
		l.problems = append(l.problems, "FILE_STORAGE_ROOT must be an absolute persistent path outside development")
	}
	if (cfg.WhatsApp.AppSecret == "") != (cfg.WhatsApp.VerifyToken == "") {
		l.problems = append(l.problems, "WHATSAPP_APP_SECRET and WHATSAPP_WEBHOOK_VERIFY_TOKEN must both be set or both be empty")
	}

	if cfg.EncryptionKey != "" && !looksPlaceholder(cfg.EncryptionKey) {
		// A malformed key is rejected in every mode: a dev process that boots
		// with a key the secrets package cannot use will fail on its first
		// credential write instead of at startup.
		if _, err := cfg.RequireEncryptionKey(); err != nil {
			l.problems = append(l.problems, err.Error())
		}
	}

	if cfg.Mode != ModeDevelopment {
		check := func(name, v string) {
			if v == "" || looksPlaceholder(v) {
				l.problems = append(l.problems, name+" is required outside development")
			}
		}
		check("APP_ENCRYPTION_KEY", cfg.EncryptionKey)
		if cfg.Auth.Mode == AuthModeApp {
			check("SESSION_SIGNING_KEY", cfg.Auth.SessionKey)
		}
		if cfg.WhatsApp.AppSecret != "" {
			check("WHATSAPP_APP_SECRET", cfg.WhatsApp.AppSecret)
			check("WHATSAPP_WEBHOOK_VERIFY_TOKEN", cfg.WhatsApp.VerifyToken)
		}
	}
}

// RequireEncryptionKey returns the decoded credential-encryption key or an error
// naming the variable, without ever including the key itself.
func (c Config) RequireEncryptionKey() ([]byte, error) {
	if c.EncryptionKey == "" || looksPlaceholder(c.EncryptionKey) {
		return nil, fmt.Errorf("config: APP_ENCRYPTION_KEY is required to read or write provider credentials")
	}
	raw, err := decodeBase64Key(c.EncryptionKey)
	if err != nil {
		return nil, fmt.Errorf("config: APP_ENCRYPTION_KEY must be 32 base64-encoded bytes (openssl rand -base64 32): %w", err)
	}
	return raw, nil
}

func decodeBase64Key(s string) ([]byte, error) {
	// Accept the padded form produced by `openssl rand -base64 32` and the
	// unpadded form operators often paste from other tooling.
	for _, enc := range []*base64.Encoding{base64.StdEncoding, base64.RawStdEncoding} {
		b, err := enc.DecodeString(strings.TrimSpace(s))
		if err == nil {
			if len(b) != 32 {
				return nil, fmt.Errorf("key length %d, want 32", len(b))
			}
			return b, nil
		}
	}
	return nil, fmt.Errorf("not valid standard-alphabet base64")
}

func looksPlaceholder(v string) bool {
	u := strings.ToUpper(v)
	for _, m := range placeholderMarkers {
		if strings.Contains(u, strings.ToUpper(m)) {
			return true
		}
	}
	return false
}

func orDefault(key, def string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return def
}

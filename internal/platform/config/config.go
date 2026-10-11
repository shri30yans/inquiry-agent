// Package config loads and validates process configuration from the environment.
//
// Ownership: how configuration is read, defaulted and validated. It owns no
// business rules; feature flags are deliberately absent here because they would
// become a home for unfinished work (see docs/decisions).
//
// Loaded values containing secrets are never included in Error strings, and
// Redacted() is the only representation suitable for logs.
package config

import (
	"encoding/base64"
	"fmt"
	"os"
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

// FileDriver selects attachment/document storage.
type FileDriver string

const (
	FileDriverLocal FileDriver = "local"
	FileDriverS3    FileDriver = "s3"
)

// Config is the validated, immutable configuration of one process.
type Config struct {
	Mode      Mode
	HTTPAddr  string
	BaseURL   string
	WorkerID  string
	LogLevel  string
	StartTime time.Time

	DB    DB
	LLM   LLM
	Agent Agent
	Mail  Mail
	Auth  Auth
	FS    FS

	Bootstrap Bootstrap
}

// DB holds Postgres connection settings.
type DB struct {
	URL       string
	MaxConns  int32
	TestURL   string
	Statement time.Duration
}

// LLM holds model-runtime limits. Timeouts and bounds are mandatory: an
// unbounded model call is a stuck worker.
type LLM struct {
	APIKey            string
	BaseURL           string
	Model             string
	Timeout           time.Duration
	MaxInputTokens    int
	MaxOutputTokens   int
	MaxConcurrentCall int
}

// Agent bounds the tool-using agent loop. Every bound is mandatory: an agent
// that can loop, call tools or spend tokens without a ceiling is an outage and
// a bill waiting to happen.
type Agent struct {
	MaxIterations      int
	MaxToolCallsPerRun int
	MaxToolResultBytes int
	WallClockTimeout   time.Duration
	MaxConcurrentRuns  int
	TotalTokenBudget   int
}

// Mail holds email synchronization bounds.
type Mail struct {
	PollInterval       time.Duration
	MaxSyncBatch       int
	MaxMessageBytes    int64
	MaxAttachmentBytes int64
	SMTPTimeout        time.Duration
	GmailPubSub        string
	GmailProjectID     string
}

// Auth holds authentication settings.
type Auth struct {
	Mode        AuthMode
	SessionKey  string
	SessionTTL  time.Duration
	SupabaseURL string
	SupabaseJWT string
}

// FS holds file storage settings.
type FS struct {
	Driver FileDriver
	Dir    string
	Bucket string
	Region string
}

// Bootstrap holds first-run seeding inputs.
type Bootstrap struct {
	OrgName   string
	UserEmail string
	Password  string
}

// placeholderMarkers are values that must never reach a running non-dev process.
var placeholderMarkers = []string{"YOUR_", "CHANGEME", "CHANGE_ME", "placeholder", "sk-xxx", "TODO"}

// Load reads configuration from environment variables, optionally seeding them
// from an env file first (path from APP_ENV_FILE, default .env).
func Load() (Config, error) {
	envFile := os.Getenv("APP_ENV_FILE")
	if envFile == "" {
		envFile = ".env"
	}
	// A missing file is fine: real deployments inject variables directly.
	if _, err := os.Stat(envFile); err == nil {
		if err := godotenv.Load(envFile); err != nil {
			return Config{}, fmt.Errorf("config: parse %s: %w", envFile, err)
		}
	}

	cfg := Config{
		StartTime: time.Now().UTC(),
	}

	mode, err := modeOf("APP_ENV", string(ModeDevelopment))
	if err != nil {
		return Config{}, err
	}
	cfg.Mode = mode
	cfg.HTTPAddr = strings.TrimSpace(orDefault("APP_HTTP_ADDR", ":8080"))
	cfg.BaseURL = strings.TrimRight(strings.TrimSpace(orDefault("APP_BASE_URL", "http://localhost:8080")), "/")
	cfg.WorkerID = strings.TrimSpace(orDefault("APP_WORKER_ID", defaultWorkerID()))
	cfg.LogLevel = strings.ToLower(strings.TrimSpace(orDefault("LOG_LEVEL", "info")))

	cfg.DB = DB{
		URL:       strings.TrimSpace(os.Getenv("DATABASE_URL")),
		TestURL:   strings.TrimSpace(os.Getenv("TEST_DATABASE_URL")),
		MaxConns:  int32(orInt("DATABASE_MAX_CONNS", 10)),
		Statement: time.Duration(orInt("DATABASE_STATEMENT_TIMEOUT_MS", 15000)) * time.Millisecond,
	}

	secs := orInt("LLM_TIMEOUT_SECONDS", 45)
	cfg.LLM = LLM{
		APIKey:            strings.TrimSpace(os.Getenv("OPENAI_API_KEY")),
		BaseURL:           strings.TrimRight(strings.TrimSpace(orDefault("OPENAI_BASE_URL", "https://api.openai.com/v1")), "/"),
		Model:             strings.TrimSpace(orDefault("OPENAI_MODEL", "gpt-4o-mini")),
		Timeout:           time.Duration(secs) * time.Second,
		MaxInputTokens:    orInt("LLM_MAX_INPUT_TOKENS", 8000),
		MaxOutputTokens:   orInt("LLM_MAX_OUTPUT_TOKENS", 1500),
		MaxConcurrentCall: orInt("LLM_MAX_CONCURRENT_CALLS", 4),
	}

	cfg.Agent = Agent{
		MaxIterations:      orInt("AGENT_MAX_ITERATIONS", 8),
		MaxToolCallsPerRun: orInt("AGENT_MAX_TOOL_CALLS", 20),
		MaxToolResultBytes: orInt("AGENT_MAX_TOOL_RESULT_BYTES", 8192),
		WallClockTimeout:   time.Duration(orInt("AGENT_WALL_CLOCK_SECONDS", 180)) * time.Second,
		TotalTokenBudget:   orInt("AGENT_TOKEN_BUDGET", 40000),
		MaxConcurrentRuns:  orInt("AGENT_MAX_CONCURRENT_RUNS", 2),
	}

	cfg.Mail = Mail{
		PollInterval:       time.Duration(orInt("IMAP_POLL_INTERVAL_SECONDS", 45)) * time.Second,
		MaxSyncBatch:       orInt("IMAP_MAX_SYNC_BATCH", 50),
		MaxMessageBytes:    int64(orInt("IMAP_MAX_MESSAGE_BYTES", 10485760)),
		MaxAttachmentBytes: int64(orInt("IMAP_MAX_ATTACHMENT_BYTES", 10485760)),
		SMTPTimeout:        time.Duration(orInt("SMTP_TIMEOUT_SECONDS", 30)) * time.Second,
		GmailPubSub:        strings.TrimSpace(os.Getenv("GMAIL_PUBSUB_SUBSCRIPTION")),
		GmailProjectID:     strings.TrimSpace(os.Getenv("GMAIL_WORKSPACE_PROJECT_ID")),
	}

	authMode := AuthMode(strings.ToLower(strings.TrimSpace(orDefault("AUTH_MODE", string(AuthModeApp)))))
	cfg.Auth = Auth{
		Mode:        authMode,
		SessionKey:  strings.TrimSpace(os.Getenv("SESSION_SIGNING_KEY")),
		SessionTTL:  time.Duration(orInt("SESSION_TTL_MINUTES", 720)) * time.Minute,
		SupabaseURL: strings.TrimRight(strings.TrimSpace(os.Getenv("SUPABASE_URL")), "/"),
		SupabaseJWT: strings.TrimSpace(os.Getenv("SUPABASE_JWT_SECRET")),
	}

	driver := FileDriver(strings.ToLower(strings.TrimSpace(orDefault("FILE_STORAGE_DRIVER", string(FileDriverLocal)))))
	cfg.FS = FS{
		Driver: driver,
		Dir:    strings.TrimSpace(orDefault("LOCAL_STORAGE_DIR", "./var/storage")),
		Bucket: strings.TrimSpace(os.Getenv("S3_BUCKET")),
		Region: strings.TrimSpace(os.Getenv("S3_REGION")),
	}

	cfg.Bootstrap = Bootstrap{
		OrgName:   strings.TrimSpace(os.Getenv("BOOTSTRAP_ORG_NAME")),
		UserEmail: strings.ToLower(strings.TrimSpace(os.Getenv("BOOTSTRAP_USER_EMAIL"))),
		Password:  os.Getenv("BOOTSTRAP_USER_PASSWORD"),
	}

	if err := cfg.validate(); err != nil {
		return Config{}, err
	}
	return cfg, nil
}

func (c Config) validate() error {
	var problems []string

	switch c.Mode {
	case ModeDevelopment, ModeStaging, ModeProduction:
	default:
		problems = append(problems, fmt.Sprintf("APP_ENV %q must be development, staging or production", c.Mode))
	}

	if c.DB.URL == "" {
		problems = append(problems, "DATABASE_URL is required")
	}
	if c.DB.MaxConns <= 0 || c.DB.MaxConns > 200 {
		problems = append(problems, "DATABASE_MAX_CONNS must be between 1 and 200")
	}
	if c.WorkerID == "" {
		problems = append(problems, "APP_WORKER_ID is required")
	}

	switch c.Auth.Mode {
	case AuthModeApp:
		if len(c.Auth.SessionKey) < 32 {
			problems = append(problems, "SESSION_SIGNING_KEY must be at least 32 characters")
		}
	case AuthModeSupabase:
		if c.Auth.SupabaseURL == "" || c.Auth.SupabaseJWT == "" {
			problems = append(problems, "AUTH_MODE=supabase requires SUPABASE_URL and SUPABASE_JWT_SECRET")
		}
	default:
		problems = append(problems, fmt.Sprintf("AUTH_MODE %q must be app or supabase", c.Auth.Mode))
	}

	if c.LLM.Timeout <= 0 || c.LLM.Timeout > 5*time.Minute {
		problems = append(problems, "LLM_TIMEOUT_SECONDS must be between 1 and 300")
	}
	if c.LLM.MaxConcurrentCall <= 0 {
		problems = append(problems, "LLM_MAX_CONCURRENT_CALLS must be positive")
	}
	if c.Agent.MaxIterations < 1 || c.Agent.MaxIterations > 24 {
		problems = append(problems, "AGENT_MAX_ITERATIONS must be between 1 and 24")
	}
	if c.Agent.MaxToolCallsPerRun < 1 || c.Agent.MaxToolCallsPerRun > 100 {
		problems = append(problems, "AGENT_MAX_TOOL_CALLS must be between 1 and 100")
	}
	if c.Agent.MaxToolResultBytes < 512 || c.Agent.MaxToolResultBytes > 65536 {
		problems = append(problems, "AGENT_MAX_TOOL_RESULT_BYTES must be between 512 and 65536")
	}
	if c.Agent.WallClockTimeout < 10*time.Second || c.Agent.WallClockTimeout > 15*time.Minute {
		problems = append(problems, "AGENT_WALL_CLOCK_SECONDS must be between 10 and 900")
	}
	if c.Agent.TotalTokenBudget < c.LLM.MaxInputTokens {
		problems = append(problems, "AGENT_TOKEN_BUDGET must be at least LLM_MAX_INPUT_TOKENS")
	}
	if c.Agent.MaxConcurrentRuns <= 0 {
		problems = append(problems, "AGENT_MAX_CONCURRENT_RUNS must be positive")
	}
	if c.Mail.PollInterval < 5*time.Second {
		problems = append(problems, "IMAP_POLL_INTERVAL_SECONDS must be at least 5 to avoid hammering providers")
	}
	if c.Mail.MaxSyncBatch <= 0 || c.Mail.MaxSyncBatch > 1000 {
		problems = append(problems, "IMAP_MAX_SYNC_BATCH must be between 1 and 1000")
	}

	switch c.FS.Driver {
	case FileDriverLocal:
		if c.FS.Dir == "" {
			problems = append(problems, "LOCAL_STORAGE_DIR is required for the local driver")
		}
	case FileDriverS3:
		if c.FS.Bucket == "" {
			problems = append(problems, "S3_BUCKET is required for the s3 driver")
		}
	default:
		problems = append(problems, fmt.Sprintf("FILE_STORAGE_DRIVER %q is not supported", c.FS.Driver))
	}

	if c.Mode != ModeDevelopment {
		for _, p := range c.secrets() {
			if p.missing {
				problems = append(problems, p.name+" is required outside development")
			}
		}
		if c.Bootstrap.Password != "" && len(c.Bootstrap.Password) < 12 {
			problems = append(problems, "BOOTSTRAP_USER_PASSWORD must be at least 12 characters outside development")
		}
	}

	if len(problems) > 0 {
		return fmt.Errorf("config: invalid configuration:\n  - %s", strings.Join(problems, "\n  - "))
	}
	return nil
}

type secretCheck struct {
	name    string
	missing bool
}

// secrets reports which sensitive values are absent or look like placeholders.
func (c Config) secrets() []secretCheck {
	check := func(name, v string, required bool) secretCheck {
		return secretCheck{name: name, missing: required && (v == "" || looksPlaceholder(v))}
	}
	return []secretCheck{
		check("SESSION_SIGNING_KEY", c.Auth.SessionKey, c.Auth.Mode == AuthModeApp),
		check("APP_ENCRYPTION_KEY", os.Getenv("APP_ENCRYPTION_KEY"), true),
		check("OPENAI_API_KEY", c.LLM.APIKey, true),
	}
}

// EncryptionKey returns the credential-encryption key, validated by secrets().
func (c Config) EncryptionKey() string { return os.Getenv("APP_ENCRYPTION_KEY") }

// RequireEncryptionKey returns the encryption key or an error naming the
// variable, without ever including the key itself.
func (c Config) RequireEncryptionKey() ([]byte, error) {
	k := c.EncryptionKey()
	if k == "" || looksPlaceholder(k) {
		return nil, fmt.Errorf("config: APP_ENCRYPTION_KEY is required to read or write provider credentials")
	}
	raw, err := decodeBase64Key(k)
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
		if err != nil {
			continue
		}
		if len(b) != 32 {
			return nil, fmt.Errorf("key length %d, want 32", len(b))
		}
		return b, nil
	}
	return nil, fmt.Errorf("not valid base64")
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

func orInt(key string, def int) int {
	raw := strings.TrimSpace(os.Getenv(key))
	if raw == "" {
		return def
	}
	v, err := strconv.Atoi(raw)
	if err != nil {
		// A malformed number must not silently become a default: an operator
		// who sets IMAP_MAX_SYNC_BATCH=abc needs to be told, not ignored.
		panic(fmt.Sprintf("config: %s=%q is not an integer", key, raw))
	}
	return v
}

func modeOf(key, def string) (Mode, error) {
	raw := strings.ToLower(strings.TrimSpace(orDefault(key, def)))
	switch Mode(raw) {
	case ModeDevelopment, ModeStaging, ModeProduction:
		return Mode(raw), nil
	default:
		return "", fmt.Errorf("config: %s=%q must be development, staging or production", key, raw)
	}
}

func defaultWorkerID() string {
	h, err := os.Hostname()
	if err != nil || h == "" {
		return "worker"
	}
	return "worker-" + h
}

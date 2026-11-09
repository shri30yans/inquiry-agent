package config_test

import (
	"encoding/base64"
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"github.com/zyphrlabs/inquiry-agent/internal/platform/config"
)

// everyVar lists each variable the loader reads, so a test can never inherit a
// value from the developer's shell or a checked-out .env file.
var everyVar = []string{
	"APP_ENV", "APP_HTTP_ADDR", "APP_BASE_URL", "LOG_LEVEL",
	"APP_ENCRYPTION_KEY",
	"DATABASE_URL", "TEST_DATABASE_URL", "DATABASE_MAX_CONNS", "DATABASE_STATEMENT_TIMEOUT_MS",
	"LLM_PROVIDER", "LLM_MODEL", "BEDROCK_REGION", "AWS_REGION", "AWS_DEFAULT_REGION", "OPENAI_API_KEY", "OPENAI_BASE_URL", "OPENAI_MODEL", "LLM_TIMEOUT_SECONDS",
	"LLM_MAX_INPUT_TOKENS", "LLM_MAX_OUTPUT_TOKENS",
	"EMAIL_POLL_INTERVAL_SECONDS", "EMAIL_MAX_SYNC_BATCH", "EMAIL_MAX_MESSAGE_BYTES",
	"EMAIL_MAX_ATTACHMENT_BYTES", "EMAIL_DIAL_TIMEOUT_SECONDS", "EMAIL_SEND_TIMEOUT_SECONDS",
	"EMAIL_READ_TIMEOUT_SECONDS",
	"TRANSACTIONAL_EMAIL_PROVIDER", "TRANSACTIONAL_EMAIL_FROM", "TRANSACTIONAL_EMAIL_SES_REGION",
	"TRANSACTIONAL_EMAIL_SES_SNS_TOPIC_ARN",
	"TRANSACTIONAL_EMAIL_SMTP_HOST", "TRANSACTIONAL_EMAIL_SMTP_PORT", "TRANSACTIONAL_EMAIL_SMTP_USERNAME",
	"TRANSACTIONAL_EMAIL_SMTP_PASSWORD", "TRANSACTIONAL_EMAIL_SMTP_TLS_MODE",
	"TRANSACTIONAL_EMAIL_POLL_INTERVAL_SECONDS", "TRANSACTIONAL_EMAIL_MAX_ATTEMPTS",
	"SUPABASE_URL", "SUPABASE_ANON_KEY", "SUPABASE_JWT_SECRET",
	"FILE_STORAGE_ROOT", "WEB_DIST_DIR", "WHATSAPP_APP_SECRET", "WHATSAPP_WEBHOOK_VERIFY_TOKEN",
}

// cleanEnv blanks the whole environment and points the env file at a path that
// does not exist, so Load() reads only what the test sets.
func cleanEnv(t *testing.T) {
	t.Helper()
	t.Setenv("APP_ENV_FILE", filepath.Join(t.TempDir(), "absent.env"))
	for _, k := range everyVar {
		t.Setenv(k, "")
	}
}

// dev sets the minimum a development process needs to boot.
func dev(t *testing.T) {
	t.Helper()
	cleanEnv(t)
	t.Setenv("DATABASE_URL", "postgres://app@localhost:5432/inquiry_agent?sslmode=disable")
	t.Setenv("SUPABASE_URL", "https://project.supabase.co")
	t.Setenv("SUPABASE_ANON_KEY", "public-anon-key")
}

func load(t *testing.T) (config.Config, error) {
	t.Helper()
	return config.Load()
}

func TestLoadAppliesDefaults(t *testing.T) {
	dev(t)
	cfg, err := load(t)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.Mode != config.ModeDevelopment {
		t.Errorf("Mode = %q", cfg.Mode)
	}
	if cfg.DB.MaxConns != 10 {
		t.Errorf("DB.MaxConns = %d, want 10", cfg.DB.MaxConns)
	}
	if cfg.DB.Statement.String() != "15s" {
		t.Errorf("DB.Statement = %s, want 15s", cfg.DB.Statement)
	}
	if cfg.Mail.PollInterval.String() != "45s" {
		t.Errorf("Mail.PollInterval = %s", cfg.Mail.PollInterval)
	}
	if cfg.BaseURL != "http://localhost:8080" {
		t.Errorf("BaseURL = %q", cfg.BaseURL)
	}
	if cfg.LLM.Model != "gpt-4o-mini" {
		t.Errorf("LLM.Model = %q", cfg.LLM.Model)
	}
	if cfg.LLM.MaxOutputTokens != 1500 {
		t.Errorf("LLM.MaxOutputTokens = %d", cfg.LLM.MaxOutputTokens)
	}
	if cfg.LLM.MaxInputTokens != 8000 {
		t.Errorf("LLM.MaxInputTokens = %d, want the default 8000", cfg.LLM.MaxInputTokens)
	}
	if cfg.TransactionalEmail.Provider != "console" || cfg.TransactionalEmail.MaxAttempts != 8 {
		t.Errorf("TransactionalEmail defaults = %+v", cfg.TransactionalEmail)
	}
}

// A malformed number must be reported like any other mistake. Panicking here
// would crash the process on the first bad variable and hide every other
// problem in the same file, which is exactly what an operator triaging a
// failed deploy cannot afford.
func TestMalformedIntegersAreReportedNotPanicked(t *testing.T) {
	dev(t)
	t.Setenv("DATABASE_MAX_CONNS", "abc")
	t.Setenv("EMAIL_MAX_SYNC_BATCH", "50.5")
	t.Setenv("LLM_MAX_OUTPUT_TOKENS", "many")

	_, err := load(t)
	if err == nil {
		t.Fatal("Load accepted three non-integer values")
	}
	for _, want := range []string{"DATABASE_MAX_CONNS", "EMAIL_MAX_SYNC_BATCH", "LLM_MAX_OUTPUT_TOKENS"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error omits %s:\n%v", want, err)
		}
	}
}

func TestMissingDatabaseURLFails(t *testing.T) {
	cleanEnv(t)
	t.Setenv("SUPABASE_URL", "https://project.supabase.co")
	t.Setenv("SUPABASE_ANON_KEY", "public-anon-key")
	if _, err := load(t); err == nil || !strings.Contains(err.Error(), "DATABASE_URL is required") {
		t.Fatalf("Load with no DATABASE_URL: %v", err)
	}
}

// .env.example ships placeholder values so a copy is obvious. Booting with one
// connected to a host called "YOUR_PG_USER" is a confusing failure, so it is
// refused at startup in every mode.
func TestPlaceholderDatabaseURLRejected(t *testing.T) {
	dev(t)
	t.Setenv("DATABASE_URL", "postgres://YOUR_PG_USER@localhost:5432/inquiry_agent")
	if _, err := load(t); err == nil || !strings.Contains(err.Error(), "placeholder") {
		t.Fatalf("Load accepted a placeholder DATABASE_URL: %v", err)
	}
}

func TestSecretsRequiredOutsideDevelopment(t *testing.T) {
	for _, mode := range []string{"staging", "production"} {
		t.Run(mode, func(t *testing.T) {
			cleanEnv(t)
			t.Setenv("APP_ENV", mode)
			t.Setenv("DATABASE_URL", "postgres://app@db.internal:5432/inquiry_agent?sslmode=require")
			cfg, err := load(t)
			if err == nil {
				t.Fatalf("Load in %s succeeded with no secrets: %+v", mode, cfg)
			}
			for _, want := range []string{"APP_ENCRYPTION_KEY", "SUPABASE_URL"} {
				if !strings.Contains(err.Error(), want) {
					t.Errorf("error omits %s:\n%v", want, err)
				}
			}
		})
	}
}

func TestProductionAcceptsCompleteEnvironment(t *testing.T) {
	cleanEnv(t)
	t.Setenv("APP_ENV", "production")
	t.Setenv("DATABASE_URL", "postgres://app:pw@db.internal:5432/inquiry_agent?sslmode=require")
	t.Setenv("SUPABASE_URL", "https://project.supabase.co")
	t.Setenv("SUPABASE_ANON_KEY", "public-anon-key")
	t.Setenv("OPENAI_API_KEY", "real-looking-key-value")
	t.Setenv("APP_ENCRYPTION_KEY", base64.StdEncoding.EncodeToString(make([]byte, 32)))
	t.Setenv("FILE_STORAGE_ROOT", "/var/lib/inquiry/attachments")
	t.Setenv("TRANSACTIONAL_EMAIL_PROVIDER", "ses")
	t.Setenv("TRANSACTIONAL_EMAIL_FROM", "notify@example.com")
	t.Setenv("TRANSACTIONAL_EMAIL_SES_REGION", "eu-west-1")
	if cfg, err := load(t); err != nil {
		t.Fatalf("Load: %v (%+v)", err, cfg)
	}
}

func TestProductionRejectsRelativeFileStorage(t *testing.T) {
	cleanEnv(t)
	t.Setenv("APP_ENV", "production")
	t.Setenv("DATABASE_URL", "postgres://app:pw@db.internal:5432/inquiry_agent?sslmode=require")
	t.Setenv("SUPABASE_URL", "https://project.supabase.co")
	t.Setenv("SUPABASE_ANON_KEY", "public-anon-key")
	t.Setenv("APP_ENCRYPTION_KEY", base64.StdEncoding.EncodeToString(make([]byte, 32)))
	t.Setenv("FILE_STORAGE_ROOT", ".data/attachments")
	_, err := load(t)
	if err == nil || !strings.Contains(err.Error(), "FILE_STORAGE_ROOT") {
		t.Fatalf("Load with a relative FILE_STORAGE_ROOT err = %v, want a FILE_STORAGE_ROOT problem", err)
	}
}

func TestWebDistDirDefaultsToTheBuildOutput(t *testing.T) {
	dev(t)
	cfg, err := load(t)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.Web.DistDir != "apps/web/dist" {
		t.Fatalf("Web.DistDir = %q, want apps/web/dist", cfg.Web.DistDir)
	}
}

func TestUnknownAppEnvRejected(t *testing.T) {
	dev(t)
	t.Setenv("APP_ENV", "stag")
	if _, err := load(t); err == nil || !strings.Contains(err.Error(), "APP_ENV") {
		t.Fatalf("Load accepted APP_ENV=stag: %v", err)
	}
}

func TestProcessBoundsValidated(t *testing.T) {
	cases := []struct{ key, value string }{
		{"LLM_TIMEOUT_SECONDS", "301"},
		{"LLM_MAX_INPUT_TOKENS", "255"},
		{"LLM_MAX_OUTPUT_TOKENS", "8001"},
		{"EMAIL_POLL_INTERVAL_SECONDS", "1"},
		{"DATABASE_MAX_CONNS", "0"},
		{"DATABASE_MAX_CONNS", "201"},
	}
	for _, c := range cases {
		t.Run(fmt.Sprintf("%s=%s", c.key, c.value), func(t *testing.T) {
			dev(t)
			t.Setenv(c.key, c.value)
			if _, err := load(t); err == nil {
				t.Fatalf("Load accepted %s=%s", c.key, c.value)
			}
		})
	}
}

// One run of the whole suite must list every problem, not the first one.
func TestErrorListsEveryProblem(t *testing.T) {
	cleanEnv(t)
	t.Setenv("SUPABASE_URL", "short")
	t.Setenv("LLM_TIMEOUT_SECONDS", "0")
	_, err := load(t)
	if err == nil {
		t.Fatal("expected problems")
	}
	for _, want := range []string{"DATABASE_URL", "SUPABASE_URL", "LLM_TIMEOUT_SECONDS"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error omits %s:\n%v", want, err)
		}
	}
	if n := strings.Count(err.Error(), "\n  - "); n < 3 {
		t.Errorf("expected at least 3 reported problems, got %d:\n%v", n+1, err)
	}
}

func TestSupabaseAuthIsRequired(t *testing.T) {
	dev(t)
	t.Setenv("SUPABASE_URL", "")
	if _, err := load(t); err == nil || !strings.Contains(err.Error(), "SUPABASE_URL") {
		t.Fatalf("Load accepted missing Supabase config: %v", err)
	}
}

func TestRequireEncryptionKey(t *testing.T) {
	cases := []struct {
		name    string
		value   string
		wantErr bool
	}{
		{"empty", "", true},
		{"placeholder", "CHANGEME", true},
		{"thirty one bytes", base64.StdEncoding.EncodeToString(make([]byte, 31)), true},
		{"thirty three bytes", base64.StdEncoding.EncodeToString(make([]byte, 33)), true},
		{"not base64", "not base64 at all !!", true},
		{"standard base64", base64.StdEncoding.EncodeToString([]byte(strings.Repeat("a", 32))), false},
		{"unpadded base64", base64.RawStdEncoding.EncodeToString([]byte(strings.Repeat("a", 32))), false},
		// `openssl rand -base64 32` is the documented generator and it uses the
		// standard alphabet. Accepting a URL-safe variant too would mean two
		// encodings for one secret, so the odd one is refused with a message
		// naming the command that produces the right form.
		{"url safe alphabet", base64.URLEncoding.EncodeToString(bytes32With(0xff)), true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			cfg := config.Config{EncryptionKey: c.value, Mode: config.ModeDevelopment}
			raw, err := cfg.RequireEncryptionKey()
			if c.wantErr {
				if err == nil {
					t.Fatalf("accepted %q and returned %d bytes", c.name, len(raw))
				}
				if c.value != "" && strings.Contains(err.Error(), c.value) {
					t.Errorf("error echoes the key: %v", err)
				}
				return
			}
			if err != nil {
				t.Fatalf("rejected a valid key: %v", err)
			}
			if len(raw) != 32 {
				t.Fatalf("decoded %d bytes, want 32", len(raw))
			}
		})
	}
}

// A key that cannot be decoded must stop the whole configuration from loading:
// starting a process that will fail on its first credential write is worse.
func TestMalformedEncryptionKeyStopsLoad(t *testing.T) {
	dev(t)
	t.Setenv("APP_ENCRYPTION_KEY", base64.StdEncoding.EncodeToString(make([]byte, 16)))
	if _, err := load(t); err == nil || !strings.Contains(err.Error(), "APP_ENCRYPTION_KEY") {
		t.Fatalf("Load accepted a 16-byte encryption key: %v", err)
	}
}

func bytes32With(b byte) []byte {
	out := make([]byte, 32)
	for i := range out {
		out[i] = b
	}
	return out
}

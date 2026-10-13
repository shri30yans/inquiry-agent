package migrate

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// dirWith writes a migrations directory from a map of file name to contents.
func dirWith(t *testing.T, files map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	for name, body := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func TestLoadPairsUpDownAndSorts(t *testing.T) {
	dir := dirWith(t, map[string]string{
		"0002_widgets.sql":      "CREATE TABLE widgets (id text);",
		"0002_widgets.down.sql": "DROP TABLE widgets;",
		"0001_things.sql":       "CREATE TABLE things (id text);",
		"README.md":             "notes that must not be treated as a migration",
		"notes.sql":             "a file with no version prefix is ignored",
	})

	ms, err := Load(dir)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if len(ms) != 2 {
		t.Fatalf("loaded %d migrations, want 2: %+v", len(ms), ms)
	}
	if ms[0].Version != 1 || ms[0].Name != "things" {
		t.Errorf("first = %+v", ms[0])
	}
	if ms[1].Version != 2 || ms[1].Name != "widgets" {
		t.Errorf("second = %+v", ms[1])
	}
	if ms[1].Down != "DROP TABLE widgets;" {
		t.Errorf("down file not paired: %q", ms[1].Down)
	}
	if ms[0].Down != "" {
		t.Errorf("version 1 unexpectedly reversible: %q", ms[0].Down)
	}
	if len(ms[0].Hash) != 64 {
		t.Errorf("checksum %q is not a sha256 hex string", ms[0].Hash)
	}
}

// The checksum is what detects a file edited after it was applied, so it must
// change when the file changes and stay stable when it does not.
func TestChecksumTracksFileContents(t *testing.T) {
	files := map[string]string{"0001_a.sql": "SELECT 1;"}
	first, err := Load(dirWith(t, files))
	if err != nil {
		t.Fatal(err)
	}
	changed := map[string]string{"0001_a.sql": "SELECT 2;"}
	second, err := Load(dirWith(t, changed))
	if err != nil {
		t.Fatal(err)
	}
	again, err := Load(dirWith(t, files))
	if err != nil {
		t.Fatal(err)
	}
	if first[0].Hash == second[0].Hash {
		t.Error("different contents produced the same checksum")
	}
	if first[0].Hash != again[0].Hash {
		t.Error("identical contents produced different checksums")
	}
}

func TestLoadRejectsBrokenDirectories(t *testing.T) {
	cases := []struct {
		name  string
		files map[string]string
		want  string
	}{
		{
			name:  "gap in versions",
			files: map[string]string{"0001_a.sql": "SELECT 1;", "0003_c.sql": "SELECT 3;"},
			want:  "contiguous",
		},
		{
			name:  "does not start at one",
			files: map[string]string{"0002_b.sql": "SELECT 2;"},
			want:  "contiguous",
		},
		{
			name:  "zero version",
			files: map[string]string{"0000_a.sql": "SELECT 1;"},
			want:  "zero version",
		},
		{
			name:  "duplicate up file",
			files: map[string]string{"0001_a.sql": "SELECT 1;", "0001_b.sql": "SELECT 2;"},
			want:  "duplicate up file",
		},
		{
			name:  "duplicate down file",
			files: map[string]string{"0001_a.sql": "SELECT 1;", "0001_a.down.sql": "SELECT 1;", "0001_a.down.down.sql": "x;"},
			want:  "duplicate down file",
		},
		{
			name:  "down without up",
			files: map[string]string{"0001_a.down.sql": "SELECT 1;"},
			want:  "no up file",
		},
		{
			name:  "empty migration name",
			files: map[string]string{"0001_.sql": "SELECT 1;"},
			want:  "no migration name",
		},
		{
			name:  "destructive up",
			files: map[string]string{"0001_a.sql": "DROP SCHEMA public CASCADE;"},
			want:  "destroys a database or schema",
		},
		{
			name:  "destructive down",
			files: map[string]string{"0001_a.sql": "SELECT 1;", "0001_a.down.sql": "create database mischief;"},
			want:  "destroys a database or schema",
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			_, err := Load(dirWith(t, c.files))
			if err == nil {
				t.Fatalf("Load accepted %s", c.name)
			}
			if !strings.Contains(err.Error(), c.want) {
				t.Errorf("error %q does not mention %q", err, c.want)
			}
		})
	}
}

func TestLoadMissingDirectory(t *testing.T) {
	if _, err := Load(filepath.Join(t.TempDir(), "absent")); err == nil {
		t.Fatal("Load accepted a directory that does not exist")
	}
}

func TestIsDisposable(t *testing.T) {
	cases := []struct {
		db, host string
		want     bool
	}{
		{"inquiry_agent_test", "localhost", true},
		{"inquiry_agent_local", "127.0.0.1", true},
		{"inquiry_agent_dev", "::1", true},
		// pgx reports a Unix socket directory in Host when the URL has no host,
		// and a socket only exists on this machine.
		{"inquiry_agent_ci", "/private/tmp", true},
		{"inquiry_agent", "localhost", false},
		{"inquiry_agent_prod", "localhost", false},
		// An absent host means the caller did not say where the database is, so
		// the guard cannot prove it is local.
		{"inquiry_agent_ci", "", false},
		// A disposable-looking name on a remote host is still off limits: a
		// staging replica is named like a test database more often than anyone
		// admits.
		{"inquiry_agent_test", "db.internal", false},
		{"inquiry_agent_test", "supa(co).pooler-1.neon.tech", false},
	}
	for _, c := range cases {
		if got := IsDisposable(c.db, c.host); got != c.want {
			t.Errorf("IsDisposable(%q, %q) = %v, want %v", c.db, c.host, got, c.want)
		}
	}
}

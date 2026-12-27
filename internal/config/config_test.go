package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLoadMissingFile(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), "missing.toml")

	cfg, err := Load(path)
	if err != nil {
		t.Fatalf("Load should not fail for missing file: %v", err)
	}
	if cfg.NotificationSoundPath() != "" {
		t.Fatalf("expected empty sound path, got %q", cfg.NotificationSoundPath())
	}

	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("config should be auto-created: %v", err)
	}
	if !strings.Contains(string(data), "[notification]") {
		t.Fatalf("default config content is unexpected: %q", string(data))
	}
}

func TestLoadNotificationSoundFromTable(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), "config.toml")
	content := `
[notification]
sound_file = "/tmp/custom.wav"
`
	if err := writeFile(path, content); err != nil {
		t.Fatalf("write config: %v", err)
	}

	cfg, err := Load(path)
	if err != nil {
		t.Fatalf("Load failed: %v", err)
	}
	if got := cfg.NotificationSoundPath(); got != "/tmp/custom.wav" {
		t.Fatalf("unexpected NotificationSoundPath: %q", got)
	}
}

func TestLoadNotificationSoundFromFlatKey(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), "config.toml")
	content := `notification_sound_file = '/tmp/flat.wav'`
	if err := writeFile(path, content); err != nil {
		t.Fatalf("write config: %v", err)
	}

	cfg, err := Load(path)
	if err != nil {
		t.Fatalf("Load failed: %v", err)
	}
	if got := cfg.NotificationSoundPath(); got != "/tmp/flat.wav" {
		t.Fatalf("unexpected NotificationSoundPath: %q", got)
	}
}

func TestTableValueTakesPrecedence(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), "config.toml")
	content := `
notification_sound_file = "/tmp/flat.wav"
[notification]
sound_file = "/tmp/table.wav"
`
	if err := writeFile(path, content); err != nil {
		t.Fatalf("write config: %v", err)
	}

	cfg, err := Load(path)
	if err != nil {
		t.Fatalf("Load failed: %v", err)
	}
	if got := cfg.NotificationSoundPath(); got != "/tmp/table.wav" {
		t.Fatalf("expected table key precedence, got %q", got)
	}
}

func TestResolveNotificationSoundPath(t *testing.T) {
	t.Parallel()

	configPath := filepath.Join("/tmp", "shoku-home", "config.toml")
	relative := "sounds/notify.wav"
	got := ResolveNotificationSoundPath(configPath, relative)
	want := filepath.Clean("/tmp/shoku-home/sounds/notify.wav")
	if got != want {
		t.Fatalf("relative path resolution mismatch: got %q, want %q", got, want)
	}
}

func TestLoadWithInlineComment(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), "config.toml")
	content := `notification_sound_file = "/tmp/flat.wav" # comment`
	if err := writeFile(path, content); err != nil {
		t.Fatalf("write config: %v", err)
	}

	cfg, err := Load(path)
	if err != nil {
		t.Fatalf("Load failed: %v", err)
	}
	if got := cfg.NotificationSoundPath(); got != "/tmp/flat.wav" {
		t.Fatalf("unexpected NotificationSoundPath: %q", got)
	}
}

func TestLoadNotificationSoundFromDottedKey(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), "config.toml")
	content := `notification.sound_file = "/tmp/dotted.wav"`
	if err := writeFile(path, content); err != nil {
		t.Fatalf("write config: %v", err)
	}

	cfg, err := Load(path)
	if err != nil {
		t.Fatalf("Load failed: %v", err)
	}
	if got := cfg.NotificationSoundPath(); got != "/tmp/dotted.wav" {
		t.Fatalf("unexpected NotificationSoundPath: %q", got)
	}
}

func TestInvalidTargetValueReturnsError(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), "config.toml")
	content := `notification_sound_file = "unterminated`
	if err := writeFile(path, content); err != nil {
		t.Fatalf("write config: %v", err)
	}

	_, err := Load(path)
	if err == nil {
		t.Fatal("expected parse error")
	}
	if !strings.Contains(err.Error(), "parse config") {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestLoadDoesNotOverwriteExistingFile(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), "config.toml")
	content := `notification_sound_file = "/tmp/existing.wav"`
	if err := writeFile(path, content); err != nil {
		t.Fatalf("write config: %v", err)
	}

	cfg, err := Load(path)
	if err != nil {
		t.Fatalf("Load failed: %v", err)
	}
	if got := cfg.NotificationSoundPath(); got != "/tmp/existing.wav" {
		t.Fatalf("unexpected NotificationSoundPath: %q", got)
	}
}

func writeFile(path, content string) error {
	return os.WriteFile(path, []byte(content), 0o644)
}

func TestLoadArchiveDefaultsWhenKeyMissing(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), "config.toml")
	if err := writeFile(path, `notification_sound_file = ""`); err != nil {
		t.Fatalf("write config: %v", err)
	}

	cfg, err := Load(path)
	if err != nil {
		t.Fatalf("Load failed: %v", err)
	}
	if cfg.Archive.UnusedTaskDays != DefaultUnusedTaskDays {
		t.Fatalf("expected default %d, got %d", DefaultUnusedTaskDays, cfg.Archive.UnusedTaskDays)
	}
}

func TestLoadArchiveDefaultsWhenTableHasNoKey(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), "config.toml")
	if err := writeFile(path, "[archive]\n"); err != nil {
		t.Fatalf("write config: %v", err)
	}

	cfg, err := Load(path)
	if err != nil {
		t.Fatalf("Load failed: %v", err)
	}
	if cfg.Archive.UnusedTaskDays != DefaultUnusedTaskDays {
		t.Fatalf("expected default %d, got %d", DefaultUnusedTaskDays, cfg.Archive.UnusedTaskDays)
	}
}

func TestLoadArchiveZeroDisables(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), "config.toml")
	content := `
[archive]
unused_task_days = 0
`
	if err := writeFile(path, content); err != nil {
		t.Fatalf("write config: %v", err)
	}

	cfg, err := Load(path)
	if err != nil {
		t.Fatalf("Load failed: %v", err)
	}
	if cfg.Archive.UnusedTaskDays != 0 {
		t.Fatalf("explicit 0 should disable auto-archive, got %d", cfg.Archive.UnusedTaskDays)
	}
}

func TestDefaultConfigUsesDefaultArchiveDays(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), "config.toml")
	cfg, err := Load(path)
	if err != nil {
		t.Fatalf("Load failed: %v", err)
	}
	if cfg.Archive.UnusedTaskDays != DefaultUnusedTaskDays {
		t.Fatalf("expected default %d, got %d", DefaultUnusedTaskDays, cfg.Archive.UnusedTaskDays)
	}

	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read default config: %v", err)
	}
	if !strings.Contains(string(data), "[archive]") || !strings.Contains(string(data), "unused_task_days = 30") {
		t.Fatalf("default config should contain archive setting: %q", string(data))
	}
}

func TestLoadArchiveUnusedTaskDays(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), "config.toml")
	content := `
[archive]
unused_task_days = 30
`
	if err := writeFile(path, content); err != nil {
		t.Fatalf("write config: %v", err)
	}

	cfg, err := Load(path)
	if err != nil {
		t.Fatalf("Load failed: %v", err)
	}
	if cfg.Archive.UnusedTaskDays != 30 {
		t.Fatalf("unexpected UnusedTaskDays: %d", cfg.Archive.UnusedTaskDays)
	}
}

func TestLoadArchiveNegativeDaysReturnsError(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), "config.toml")
	content := `
[archive]
unused_task_days = -1
`
	if err := writeFile(path, content); err != nil {
		t.Fatalf("write config: %v", err)
	}

	_, err := Load(path)
	if err == nil {
		t.Fatal("expected validation error")
	}
	if !strings.Contains(err.Error(), "unused_task_days") {
		t.Fatalf("unexpected error: %v", err)
	}
}

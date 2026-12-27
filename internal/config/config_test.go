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

func TestSaveRoundTrip(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), "config.toml")
	cfg := Default()
	cfg.Archive.UnusedTaskDays = 14
	cfg.Notification.SoundFile = "sounds/notify.wav"

	if err := Save(path, cfg); err != nil {
		t.Fatalf("Save failed: %v", err)
	}

	loaded, err := Load(path)
	if err != nil {
		t.Fatalf("Load failed: %v", err)
	}
	if loaded.Archive.UnusedTaskDays != 14 {
		t.Fatalf("unexpected UnusedTaskDays: %d", loaded.Archive.UnusedTaskDays)
	}
	if got := loaded.NotificationSoundPath(); got != "sounds/notify.wav" {
		t.Fatalf("unexpected NotificationSoundPath: %q", got)
	}

	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read saved config: %v", err)
	}
	for _, want := range []string{"# shoku 設定ファイル", "[notification]", "[archive]", "# 0 の場合は自動アーカイブしません。"} {
		if !strings.Contains(string(data), want) {
			t.Fatalf("saved config should contain %q: %s", want, data)
		}
	}
}

func TestSaveZeroDaysIsKept(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), "config.toml")
	cfg := Default()
	cfg.Archive.UnusedTaskDays = 0
	if err := Save(path, cfg); err != nil {
		t.Fatalf("Save failed: %v", err)
	}

	loaded, err := Load(path)
	if err != nil {
		t.Fatalf("Load failed: %v", err)
	}
	if loaded.Archive.UnusedTaskDays != 0 {
		t.Fatalf("explicit 0 should survive save, got %d", loaded.Archive.UnusedTaskDays)
	}
}

func TestSaveMovesLegacyFlatKeyToTable(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), "config.toml")
	if err := writeFile(path, `notification_sound_file = "/tmp/flat.wav" # hand-written comment`); err != nil {
		t.Fatalf("write config: %v", err)
	}

	cfg, err := Load(path)
	if err != nil {
		t.Fatalf("Load failed: %v", err)
	}
	if err := Save(path, cfg); err != nil {
		t.Fatalf("Save failed: %v", err)
	}

	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read saved config: %v", err)
	}
	content := string(data)
	if strings.Contains(content, "notification_sound_file") {
		t.Fatalf("legacy flat key should not be written: %s", content)
	}
	if strings.Contains(content, "hand-written comment") {
		t.Fatalf("hand-written comments are expected to be dropped: %s", content)
	}

	loaded, err := Load(path)
	if err != nil {
		t.Fatalf("Load after save failed: %v", err)
	}
	if got := loaded.NotificationSoundPath(); got != "/tmp/flat.wav" {
		t.Fatalf("sound file should be kept, got %q", got)
	}
}

func TestSaveRejectsInvalidConfig(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), "config.toml")
	original := "[archive]\nunused_task_days = 7\n"
	if err := writeFile(path, original); err != nil {
		t.Fatalf("write config: %v", err)
	}

	for _, days := range []int{-1, MaxUnusedTaskDays + 1} {
		cfg := Default()
		cfg.Archive.UnusedTaskDays = days
		if err := Save(path, cfg); err == nil {
			t.Fatalf("Save should reject %d", days)
		}
	}

	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read config: %v", err)
	}
	if string(data) != original {
		t.Fatalf("file should be unchanged after rejected save: %q", data)
	}
}

func TestSaveKeepsSymlinkAndMode(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	target := filepath.Join(dir, "dotfiles", "shoku.toml")
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	if err := os.WriteFile(target, []byte("[archive]\nunused_task_days = 7\n"), 0o600); err != nil {
		t.Fatalf("write target: %v", err)
	}
	link := filepath.Join(dir, "config.toml")
	if err := os.Symlink(target, link); err != nil {
		t.Fatalf("symlink: %v", err)
	}

	cfg := Default()
	cfg.Archive.UnusedTaskDays = 21
	if err := Save(link, cfg); err != nil {
		t.Fatalf("Save failed: %v", err)
	}

	info, err := os.Lstat(link)
	if err != nil {
		t.Fatalf("lstat link: %v", err)
	}
	if info.Mode()&os.ModeSymlink == 0 {
		t.Fatal("config.toml should still be a symlink")
	}

	targetInfo, err := os.Stat(target)
	if err != nil {
		t.Fatalf("stat target: %v", err)
	}
	if targetInfo.Mode().Perm() != 0o600 {
		t.Fatalf("permission should be kept, got %v", targetInfo.Mode().Perm())
	}

	loaded, err := Load(link)
	if err != nil {
		t.Fatalf("Load failed: %v", err)
	}
	if loaded.Archive.UnusedTaskDays != 21 {
		t.Fatalf("unexpected UnusedTaskDays: %d", loaded.Archive.UnusedTaskDays)
	}

	entries, err := os.ReadDir(filepath.Dir(target))
	if err != nil {
		t.Fatalf("read dir: %v", err)
	}
	if len(entries) != 1 {
		t.Fatalf("temporary files should be cleaned up: %v", entries)
	}
}

func TestLoadArchiveTooLargeDaysReturnsError(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), "config.toml")
	if err := writeFile(path, "[archive]\nunused_task_days = 36501\n"); err != nil {
		t.Fatalf("write config: %v", err)
	}

	if _, err := Load(path); err == nil {
		t.Fatal("expected validation error")
	}
}

package config

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	toml "github.com/pelletier/go-toml/v2"
)

type Config struct {
	Notification Notification `toml:"notification"`
	Archive      Archive      `toml:"archive"`

	// Backward-compatible flat key support.
	NotificationSoundFile string `toml:"notification_sound_file"`
}

type Notification struct {
	SoundFile string `toml:"sound_file"`
}

type Archive struct {
	// UnusedTaskDays is the number of days a task may go unused before it is
	// archived automatically. 0 disables auto-archiving. When the key is
	// absent, DefaultUnusedTaskDays is used.
	UnusedTaskDays int `toml:"unused_task_days"`
}

// DefaultUnusedTaskDays applies when archive.unused_task_days is not set.
const DefaultUnusedTaskDays = 30

// MaxUnusedTaskDays bounds archive.unused_task_days. Larger values would make
// the archive cutoff date overflow.
const MaxUnusedTaskDays = 36500

// Default returns the config used for keys absent from config.toml.
func Default() Config {
	return Config{
		Archive: Archive{
			UnusedTaskDays: DefaultUnusedTaskDays,
		},
	}
}

const fileHeader = `# shoku 設定ファイル
#
# ホームの settings から保存すると、このファイルは書き直されます。
# そのとき、手で書き加えたコメントや shoku が知らない項目は消えます。

`

// fileConfig is the layout written to config.toml. The comment tags are
// emitted every time the file is written.
type fileConfig struct {
	Notification fileNotification `toml:"notification" comment:"通知"`
	Archive      fileArchive      `toml:"archive" comment:"自動アーカイブ"`
}

type fileNotification struct {
	SoundFile string `toml:"sound_file" comment:"通知音ファイルのパス。空、またはファイルが見つからない場合は通知音を鳴らしません。\n相対パスは、この設定ファイルがあるディレクトリを基準にします。"`
}

type fileArchive struct {
	UnusedTaskDays int `toml:"unused_task_days" comment:"指定した日数以上使われていないタスクを、track 開始時に自動でアーカイブします。\nアーカイブ済みタスクは、ホームの archive で確認・復元できます。\n0 の場合は自動アーカイブしません。"`
}

// Load reads config.toml. If missing, it creates a default config file.
func Load(path string) (Config, error) {
	config := Default()

	if path == "" {
		return config, fmt.Errorf("config path is required")
	}

	if err := EnsureFile(path); err != nil {
		return config, err
	}

	data, err := os.ReadFile(path)
	if err != nil {
		return config, fmt.Errorf("read config %q: %w", path, err)
	}

	if err := toml.Unmarshal(data, &config); err != nil {
		return config, fmt.Errorf("parse config %q: %w", path, err)
	}

	if err := config.Validate(); err != nil {
		return config, fmt.Errorf("invalid config %q: %w", path, err)
	}

	return config, nil
}

// Validate reports a value that shoku cannot use.
func (c Config) Validate() error {
	if c.Archive.UnusedTaskDays < 0 || c.Archive.UnusedTaskDays > MaxUnusedTaskDays {
		return fmt.Errorf(
			"archive.unused_task_days は 0 以上 %d 以下で指定してください: %d",
			MaxUnusedTaskDays,
			c.Archive.UnusedTaskDays,
		)
	}

	return nil
}

// EnsureFile creates config.toml with default content when it does not exist.
// If already present, it does nothing.
func EnsureFile(path string) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("create config directory %q: %w", dir, err)
	}

	content, err := render(Default())
	if err != nil {
		return err
	}

	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		if os.IsExist(err) {
			return nil
		}
		return fmt.Errorf("create config %q: %w", path, err)
	}
	defer file.Close()

	if _, err := file.Write(content); err != nil {
		return fmt.Errorf("write default config %q: %w", path, err)
	}

	return nil
}

// Save writes config to path, replacing the whole file. Comments written by
// hand and keys unknown to shoku are not kept. The legacy flat key
// notification_sound_file is written as [notification] sound_file.
//
// The file is replaced atomically. When path is a symlink, the link target is
// replaced so that the link itself survives.
func Save(path string, config Config) error {
	if path == "" {
		return fmt.Errorf("config path is required")
	}

	if err := config.Validate(); err != nil {
		return err
	}

	content, err := render(config)
	if err != nil {
		return err
	}

	target, mode, err := resolveSaveTarget(path)
	if err != nil {
		return err
	}

	dir := filepath.Dir(target)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("create config directory %q: %w", dir, err)
	}

	tmp, err := os.CreateTemp(dir, ".config-*.toml")
	if err != nil {
		return fmt.Errorf("create temporary config in %q: %w", dir, err)
	}
	tmpPath := tmp.Name()
	defer func() {
		// No-op after a successful rename.
		_ = os.Remove(tmpPath)
	}()

	if _, err := tmp.Write(content); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("write temporary config %q: %w", tmpPath, err)
	}
	if err := tmp.Chmod(mode); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("chmod temporary config %q: %w", tmpPath, err)
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("sync temporary config %q: %w", tmpPath, err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("close temporary config %q: %w", tmpPath, err)
	}

	if err := os.Rename(tmpPath, target); err != nil {
		return fmt.Errorf("replace config %q: %w", target, err)
	}

	return nil
}

// resolveSaveTarget follows symlinks and returns the file to replace and the
// permission bits to give it.
func resolveSaveTarget(path string) (string, os.FileMode, error) {
	target, err := filepath.EvalSymlinks(path)
	if err != nil {
		if os.IsNotExist(err) {
			return path, 0o644, nil
		}
		return "", 0, fmt.Errorf("resolve config path %q: %w", path, err)
	}

	info, err := os.Stat(target)
	if err != nil {
		return "", 0, fmt.Errorf("stat config %q: %w", target, err)
	}

	return target, info.Mode().Perm(), nil
}

func render(config Config) ([]byte, error) {
	file := fileConfig{
		Notification: fileNotification{
			SoundFile: config.NotificationSoundPath(),
		},
		Archive: fileArchive{
			UnusedTaskDays: config.Archive.UnusedTaskDays,
		},
	}

	body, err := toml.Marshal(file)
	if err != nil {
		return nil, fmt.Errorf("encode config: %w", err)
	}

	return append([]byte(fileHeader), body...), nil
}

func (c Config) NotificationSoundPath() string {
	if notificationSoundPath := strings.TrimSpace(c.Notification.SoundFile); notificationSoundPath != "" {
		return notificationSoundPath
	}

	return strings.TrimSpace(c.NotificationSoundFile)
}

// ResolveNotificationSoundPath expands ~/ and resolves relative paths against config file directory.
func ResolveNotificationSoundPath(configPath, rawPath string) string {
	notificationSoundPath := strings.TrimSpace(rawPath)
	if notificationSoundPath == "" {
		return ""
	}

	notificationSoundPath = expandHome(notificationSoundPath)
	if filepath.IsAbs(notificationSoundPath) {
		return filepath.Clean(notificationSoundPath)
	}

	if configPath == "" {
		return filepath.Clean(filepath.Join(".", notificationSoundPath))
	}

	return filepath.Clean(filepath.Join(filepath.Dir(configPath), notificationSoundPath))
}

func expandHome(path string) string {
	if path == "~" {
		home, err := os.UserHomeDir()
		if err != nil {
			return path
		}
		return home
	}

	if !strings.HasPrefix(path, "~/") {
		return path
	}

	home, err := os.UserHomeDir()
	if err != nil {
		return path
	}

	return filepath.Join(home, strings.TrimPrefix(path, "~/"))
}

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

const defaultConfigToml = `# shoku 設定ファイル
#
# 通知音ファイルを設定したい場合のみ指定してください。
# 未設定またはファイルが見つからない場合は、通知音を鳴らしません。
[notification]
sound_file = ""

# 指定した日数以上使われていないタスクを、track 開始時に自動でアーカイブします。
# アーカイブしたことは表示しません。
# アーカイブしたタスクは「最近使ったタスク一覧」に表示されなくなります。
# ホームの archive でアーカイブ済みタスクを確認・復元できます。
# 同じプロジェクトで同じ名前のタスクを新規作成しても、アーカイブは解除されます。
# 0 の場合は自動アーカイブしません。未指定の場合は 30 日です。
[archive]
unused_task_days = 30
`

// Load reads config.toml. If missing, it creates a default config file.
func Load(path string) (Config, error) {
	var config Config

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

	// Keys absent from the file keep these defaults.
	config.Archive.UnusedTaskDays = DefaultUnusedTaskDays

	if err := toml.Unmarshal(data, &config); err != nil {
		return config, fmt.Errorf("parse config %q: %w", path, err)
	}

	if err := config.validate(); err != nil {
		return config, fmt.Errorf("invalid config %q: %w", path, err)
	}

	return config, nil
}

func (c Config) validate() error {
	if c.Archive.UnusedTaskDays < 0 {
		return fmt.Errorf("archive.unused_task_days は 0 以上で指定してください: %d", c.Archive.UnusedTaskDays)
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

	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		if os.IsExist(err) {
			return nil
		}
		return fmt.Errorf("create config %q: %w", path, err)
	}
	defer file.Close()

	if _, err := file.WriteString(defaultConfigToml); err != nil {
		return fmt.Errorf("write default config %q: %w", path, err)
	}

	return nil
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

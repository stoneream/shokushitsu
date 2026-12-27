package command

import (
	"github.com/spf13/cobra"
	"github.com/stoneream/shokushitsu/internal/appenv"
	"github.com/stoneream/shokushitsu/internal/config"
	settingstui "github.com/stoneream/shokushitsu/internal/tui/settings"
)

func newSettingsCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "settings",
		Short: "設定を変更します",
		Long:  "設定画面を開きます。変更した設定は config.toml に保存します。",
		RunE: func(cmd *cobra.Command, args []string) error {
			_, err := runSettings()
			return err
		},
	}
}

// runSettings opens the settings screen. Each change is saved to config.toml
// immediately, rewriting the whole file.
func runSettings() (settingstui.Result, error) {
	configPath, err := appenv.ConfigPath()
	if err != nil {
		return settingstui.Result{}, err
	}

	cfg, err := config.Load(configPath)
	if err != nil {
		return settingstui.Result{}, err
	}

	return settingstui.Run(cfg, func(updated config.Config) error {
		return config.Save(configPath, updated)
	})
}

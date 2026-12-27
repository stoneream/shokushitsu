package command

import (
	"context"
	"fmt"
	"io"
	"time"

	"github.com/spf13/cobra"
	"github.com/stoneream/shokushitsu/internal/appenv"
	"github.com/stoneream/shokushitsu/internal/config"
	"github.com/stoneream/shokushitsu/internal/storage/sqlite"
	tracktui "github.com/stoneream/shokushitsu/internal/tui/track"
)

func newTrackCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "track",
		Short: "作業時間の計測を開始・終了します",
		Long:  "作業セッションの開始、継続、終了を管理します。",
		RunE: func(cmd *cobra.Command, args []string) error {
			result, err := runTrack(cmd.Context(), cmd.OutOrStdout())
			if err != nil {
				return err
			}
			if result.Message != "" {
				fmt.Fprintln(cmd.OutOrStdout(), result.Message)
			}

			return nil
		},
	}
}

func runTrack(ctx context.Context, out io.Writer) (tracktui.Result, error) {
	configPath, err := appenv.ConfigPath()
	if err != nil {
		return tracktui.Result{}, err
	}

	cfg, err := config.Load(configPath)
	if err != nil {
		return tracktui.Result{}, err
	}
	notificationSoundPath := config.ResolveNotificationSoundPath(
		configPath,
		cfg.NotificationSoundPath(),
	)

	dbPath, err := appenv.DBPath()
	if err != nil {
		return tracktui.Result{}, err
	}

	store, err := sqlite.Open(dbPath)
	if err != nil {
		return tracktui.Result{}, err
	}
	defer func() {
		_ = store.Close()
	}()

	archived, err := archiveUnusedTasks(ctx, store, cfg.Archive.UnusedTaskDays, time.Now())
	if err != nil {
		return tracktui.Result{}, err
	}
	if archived > 0 {
		fmt.Fprintf(out, "%d 日以上使われていないタスクを %d 件アーカイブしました。\n", cfg.Archive.UnusedTaskDays, archived)
	}

	return tracktui.Run(ctx, store, notificationSoundPath)
}

// archiveUnusedTasks archives tasks unused for unusedDays days or more.
// It does nothing when unusedDays is 0 or less.
func archiveUnusedTasks(ctx context.Context, store *sqlite.Store, unusedDays int, now time.Time) (int64, error) {
	if unusedDays <= 0 {
		return 0, nil
	}

	cutoff := now.AddDate(0, 0, -unusedDays)
	return store.ArchiveUnusedTasks(ctx, cutoff)
}

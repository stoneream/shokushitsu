package command

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/stoneream/shokushitsu/internal/storage/sqlite"
)

func TestArchiveUnusedTasks(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	now := time.Now()

	cases := []struct {
		name       string
		unusedDays int
		want       int64
	}{
		{name: "disabled", unusedDays: 0, want: 0},
		{name: "negative is disabled", unusedDays: -1, want: 0},
		{name: "used within period", unusedDays: 30, want: 0},
		{name: "unused beyond period", unusedDays: 7, want: 1},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			store, err := sqlite.Open(filepath.Join(t.TempDir(), "test.db"))
			if err != nil {
				t.Fatalf("Open failed: %v", err)
			}
			defer func() {
				_ = store.Close()
			}()

			project, err := store.GetOrCreateProject(ctx, "alpha")
			if err != nil {
				t.Fatalf("GetOrCreateProject failed: %v", err)
			}
			task, err := store.GetOrCreateTask(ctx, project.ID, "task-a")
			if err != nil {
				t.Fatalf("GetOrCreateTask failed: %v", err)
			}

			// Last used 10 days ago.
			startedAt := now.AddDate(0, 0, -10)
			session, err := store.StartSession(ctx, project.ID, task.ID, startedAt)
			if err != nil {
				t.Fatalf("StartSession failed: %v", err)
			}
			if err := store.EndSession(ctx, session.ID, startedAt.Add(time.Hour)); err != nil {
				t.Fatalf("EndSession failed: %v", err)
			}

			got, err := archiveUnusedTasks(ctx, store, tc.unusedDays, now)
			if err != nil {
				t.Fatalf("archiveUnusedTasks failed: %v", err)
			}
			if got != tc.want {
				t.Fatalf("archiveUnusedTasks = %d, want %d", got, tc.want)
			}
		})
	}
}

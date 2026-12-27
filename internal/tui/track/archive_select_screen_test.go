package track

import (
	"context"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/stoneream/shokushitsu/internal/storage/sqlite"
	"github.com/stoneream/shokushitsu/internal/tui/lib"
)

func archiveAllTasks(t *testing.T, store *sqlite.Store) {
	t.Helper()
	if _, err := store.ArchiveUnusedTasks(context.Background(), time.Now().Add(time.Hour)); err != nil {
		t.Fatalf("ArchiveUnusedTasks failed: %v", err)
	}
}

func TestArchiveSelectEnterRestoresAndStartsTracking(t *testing.T) {
	t.Parallel()

	store := openTestStore(t)
	defer func() {
		_ = store.Close()
	}()

	ctx := context.Background()
	project, err := store.GetOrCreateProject(ctx, "alpha")
	if err != nil {
		t.Fatalf("GetOrCreateProject failed: %v", err)
	}
	task, err := store.GetOrCreateTask(ctx, project.ID, "task-a")
	if err != nil {
		t.Fatalf("GetOrCreateTask failed: %v", err)
	}
	archiveAllTasks(t, store)

	app, initial, err := newArchiveApp(ctx, store, "")
	if err != nil {
		t.Fatalf("newArchiveApp failed: %v", err)
	}
	if _, ok := initial.(*archiveSelectScreen); !ok {
		t.Fatalf("expected archiveSelectScreen, got %T", initial)
	}
	if len(app.archivedTasks) != 1 {
		t.Fatalf("unexpected archived task count: %d", len(app.archivedTasks))
	}

	model := lib.New(initial, nil)
	updated, _ := model.Update(tea.KeyMsg{Type: tea.KeyEnter})
	next := updated.(*lib.Model)

	if _, ok := next.Current().(*trackingScreen); !ok {
		t.Fatalf("expected trackingScreen, got %T", next.Current())
	}
	if app.currentSession == nil || app.currentSession.TaskID != task.ID {
		t.Fatalf("expected session for restored task, got %+v", app.currentSession)
	}

	recent, err := store.ListRecentTasks(ctx)
	if err != nil {
		t.Fatalf("ListRecentTasks failed: %v", err)
	}
	if len(recent) != 1 || recent[0].TaskID != task.ID {
		t.Fatalf("restored task should be listed: %+v", recent)
	}
	archived, err := store.ListArchivedTasks(ctx)
	if err != nil {
		t.Fatalf("ListArchivedTasks failed: %v", err)
	}
	if len(archived) != 0 {
		t.Fatalf("restored task should not remain archived: %+v", archived)
	}
}

func TestArchiveSelectEnterWithoutTasksDoesNothing(t *testing.T) {
	t.Parallel()

	store := openTestStore(t)
	defer func() {
		_ = store.Close()
	}()

	app, initial, err := newArchiveApp(context.Background(), store, "")
	if err != nil {
		t.Fatalf("newArchiveApp failed: %v", err)
	}

	if view := initial.View(); !strings.Contains(view, "アーカイブ済みタスクはありません") {
		t.Fatalf("expected empty message: %s", view)
	}

	model := lib.New(initial, nil)
	updated, _ := model.Update(tea.KeyMsg{Type: tea.KeyEnter})
	next := updated.(*lib.Model)

	if _, ok := next.Current().(*archiveSelectScreen); !ok {
		t.Fatalf("expected to stay on archiveSelectScreen, got %T", next.Current())
	}
	if app.currentSession != nil {
		t.Fatal("no session should start")
	}
}

func TestArchiveSelectEscReturnsHome(t *testing.T) {
	t.Parallel()

	store := openTestStore(t)
	defer func() {
		_ = store.Close()
	}()

	app, initial, err := newArchiveApp(context.Background(), store, "")
	if err != nil {
		t.Fatalf("newArchiveApp failed: %v", err)
	}

	model := lib.New(initial, nil)
	model.Update(tea.KeyMsg{Type: tea.KeyEsc})

	if app.result.Action != ActionReturnHome {
		t.Fatalf("expected action %q, got %q", ActionReturnHome, app.result.Action)
	}
}

func TestArchiveSelectFilterAndView(t *testing.T) {
	t.Parallel()

	lastUsed := time.Date(2026, 1, 2, 12, 0, 0, 0, time.Local)
	app := &appState{
		archiveSelect: taskSelectState{filter: newAppFilterModel()},
		archivedTasks: []sqlite.ArchivedTask{
			{TaskID: 1, ProjectName: "alpha", TaskName: "write-docs", ArchivedAt: time.Date(2026, 2, 3, 12, 0, 0, 0, time.Local), LastUsedAt: &lastUsed},
			{TaskID: 2, ProjectName: "beta", TaskName: "review", ArchivedAt: time.Date(2026, 2, 4, 12, 0, 0, 0, time.Local)},
		},
	}
	screen := newArchiveSelectScreen(app)

	view := screen.View()
	if !strings.Contains(view, "write-docs") || !strings.Contains(view, "review") {
		t.Fatalf("expected both tasks: %s", view)
	}
	if !strings.Contains(view, "最終使用: 2026-01-02") || !strings.Contains(view, "アーカイブ: 2026-02-03") {
		t.Fatalf("expected dates: %s", view)
	}
	if !strings.Contains(view, "最終使用: なし") {
		t.Fatalf("expected placeholder for never-used task: %s", view)
	}

	app.archiveSelect.cursor = 1
	app.archiveSelect.filter.SetValue("alpha")
	app.clampArchiveCursor()
	if app.archiveSelect.cursor != 0 {
		t.Fatalf("cursor should be clamped, got %d", app.archiveSelect.cursor)
	}
	view = screen.View()
	if !strings.Contains(view, "write-docs") || strings.Contains(view, "review") {
		t.Fatalf("expected filtered result: %s", view)
	}

	app.archiveSelect.filter.SetValue("no-match")
	app.clampArchiveCursor()
	if view := screen.View(); !strings.Contains(view, "条件に一致するタスクはありません") {
		t.Fatalf("expected no-match message: %s", view)
	}
}

func TestNewAppNoticeMentionsArchiveWhenAllTasksArchived(t *testing.T) {
	t.Parallel()

	store := openTestStore(t)
	defer func() {
		_ = store.Close()
	}()

	ctx := context.Background()
	project, err := store.GetOrCreateProject(ctx, "alpha")
	if err != nil {
		t.Fatalf("GetOrCreateProject failed: %v", err)
	}
	if _, err := store.GetOrCreateTask(ctx, project.ID, "task-a"); err != nil {
		t.Fatalf("GetOrCreateTask failed: %v", err)
	}
	archiveAllTasks(t, store)

	app, initial, err := newApp(ctx, store, "")
	if err != nil {
		t.Fatalf("newApp failed: %v", err)
	}
	if _, ok := initial.(*projectSelectScreen); !ok {
		t.Fatalf("expected projectSelectScreen, got %T", initial)
	}
	if !strings.Contains(app.notice, "archive") {
		t.Fatalf("expected notice to mention archive: %q", app.notice)
	}
}

func TestSearchFilterAcceptsJAndK(t *testing.T) {
	t.Parallel()

	typeText := func(model *lib.Model, text string) {
		for _, r := range text {
			model.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{r}})
		}
	}

	t.Run("archive select", func(t *testing.T) {
		t.Parallel()

		app := &appState{
			archiveSelect: taskSelectState{filter: newTaskFilter()},
			archivedTasks: []sqlite.ArchivedTask{{TaskName: "jira-kaizen"}, {TaskName: "other"}},
		}
		model := lib.New(newArchiveSelectScreen(app), nil)
		typeText(model, "jk")

		if got := app.archiveSelect.filter.Value(); got != "jk" {
			t.Fatalf("filter should receive j/k, got %q", got)
		}
		if app.archiveSelect.cursor != 0 {
			t.Fatalf("j/k should not move cursor, got %d", app.archiveSelect.cursor)
		}
	})

	t.Run("task select", func(t *testing.T) {
		t.Parallel()

		app := &appState{
			taskSelect: taskSelectState{filter: newTaskFilter()},
			tasks:      []sqlite.RecentTask{{TaskName: "jira-kaizen"}, {TaskName: "other"}},
		}
		model := lib.New(newTaskSelectScreen(app), nil)
		typeText(model, "jk")

		if got := app.taskSelect.filter.Value(); got != "jk" {
			t.Fatalf("filter should receive j/k, got %q", got)
		}
		if app.taskSelect.cursor != 0 {
			t.Fatalf("j/k should not move cursor, got %d", app.taskSelect.cursor)
		}
	})
}

func TestArchiveSelectArrowKeysMoveCursor(t *testing.T) {
	t.Parallel()

	app := &appState{
		archiveSelect: taskSelectState{filter: newTaskFilter()},
		archivedTasks: []sqlite.ArchivedTask{{TaskName: "a"}, {TaskName: "b"}},
	}
	model := lib.New(newArchiveSelectScreen(app), nil)

	model.Update(tea.KeyMsg{Type: tea.KeyDown})
	if app.archiveSelect.cursor != 1 {
		t.Fatalf("down should move cursor to 1, got %d", app.archiveSelect.cursor)
	}
	model.Update(tea.KeyMsg{Type: tea.KeyDown})
	if app.archiveSelect.cursor != 1 {
		t.Fatalf("cursor should stay at last item, got %d", app.archiveSelect.cursor)
	}
	model.Update(tea.KeyMsg{Type: tea.KeyUp})
	if app.archiveSelect.cursor != 0 {
		t.Fatalf("up should move cursor to 0, got %d", app.archiveSelect.cursor)
	}
}

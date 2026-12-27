package settings

import (
	"errors"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/stoneream/shokushitsu/internal/config"
	"github.com/stoneream/shokushitsu/internal/tui/lib"
)

type saveRecorder struct {
	saved []config.Config
	err   error
}

func (recorder *saveRecorder) save(cfg config.Config) error {
	if recorder.err != nil {
		return recorder.err
	}
	recorder.saved = append(recorder.saved, cfg)
	return nil
}

func newTestModel(cfg config.Config, recorder *saveRecorder) (*appState, *lib.Model) {
	app := newApp(cfg, recorder.save)
	return app, lib.New(newListScreen(app), nil)
}

func setInput(app *appState, value string) {
	app.input.SetValue(value)
}

func TestEditArchiveDaysSaves(t *testing.T) {
	t.Parallel()

	recorder := &saveRecorder{}
	app, model := newTestModel(config.Default(), recorder)

	model.Update(tea.KeyMsg{Type: tea.KeyEnter})
	if _, ok := model.Current().(*editScreen); !ok {
		t.Fatalf("expected editScreen, got %T", model.Current())
	}
	if got := app.input.Value(); got != "30" {
		t.Fatalf("edit field should start with current value, got %q", got)
	}

	setInput(app, " 7 ")
	model.Update(tea.KeyMsg{Type: tea.KeyEnter})

	if _, ok := model.Current().(*listScreen); !ok {
		t.Fatalf("expected listScreen after save, got %T", model.Current())
	}
	if len(recorder.saved) != 1 || recorder.saved[0].Archive.UnusedTaskDays != 7 {
		t.Fatalf("unexpected saved configs: %+v", recorder.saved)
	}
	if app.cfg.Archive.UnusedTaskDays != 7 {
		t.Fatalf("app config should be updated, got %d", app.cfg.Archive.UnusedTaskDays)
	}
	view := model.View()
	if !strings.Contains(view, "7 日") || !strings.Contains(view, "保存しました") {
		t.Fatalf("list should show new value and notice: %s", view)
	}
}

func TestEditArchiveDaysZeroShowsDisabled(t *testing.T) {
	t.Parallel()

	recorder := &saveRecorder{}
	app, model := newTestModel(config.Default(), recorder)

	model.Update(tea.KeyMsg{Type: tea.KeyEnter})
	setInput(app, "0")
	model.Update(tea.KeyMsg{Type: tea.KeyEnter})

	if len(recorder.saved) != 1 || recorder.saved[0].Archive.UnusedTaskDays != 0 {
		t.Fatalf("unexpected saved configs: %+v", recorder.saved)
	}
	if view := model.View(); !strings.Contains(view, "無効") {
		t.Fatalf("0 days should be shown as disabled: %s", view)
	}
}

func TestEditArchiveDaysRejectsInvalidInput(t *testing.T) {
	t.Parallel()

	for _, input := range []string{"", "abc", "-1", "1.5", "36501"} {
		t.Run(input, func(t *testing.T) {
			t.Parallel()

			recorder := &saveRecorder{}
			app, model := newTestModel(config.Default(), recorder)

			model.Update(tea.KeyMsg{Type: tea.KeyEnter})
			setInput(app, input)
			model.Update(tea.KeyMsg{Type: tea.KeyEnter})

			if _, ok := model.Current().(*editScreen); !ok {
				t.Fatalf("should stay on editScreen, got %T", model.Current())
			}
			if len(recorder.saved) != 0 {
				t.Fatalf("invalid input must not be saved: %+v", recorder.saved)
			}
			if app.cfg.Archive.UnusedTaskDays != config.DefaultUnusedTaskDays {
				t.Fatalf("config should be unchanged, got %d", app.cfg.Archive.UnusedTaskDays)
			}
			if app.notice == "" {
				t.Fatal("expected validation notice")
			}
		})
	}
}

func TestEditKeepsScreenWhenSaveFails(t *testing.T) {
	t.Parallel()

	recorder := &saveRecorder{err: errors.New("disk full")}
	app, model := newTestModel(config.Default(), recorder)

	model.Update(tea.KeyMsg{Type: tea.KeyEnter})
	setInput(app, "7")
	model.Update(tea.KeyMsg{Type: tea.KeyEnter})

	if _, ok := model.Current().(*editScreen); !ok {
		t.Fatalf("should stay on editScreen, got %T", model.Current())
	}
	if app.cfg.Archive.UnusedTaskDays != config.DefaultUnusedTaskDays {
		t.Fatalf("config should not change when save fails, got %d", app.cfg.Archive.UnusedTaskDays)
	}
	if !strings.Contains(app.notice, "disk full") {
		t.Fatalf("notice should include the error: %q", app.notice)
	}
}

func TestEditEscCancels(t *testing.T) {
	t.Parallel()

	recorder := &saveRecorder{}
	app, model := newTestModel(config.Default(), recorder)

	model.Update(tea.KeyMsg{Type: tea.KeyEnter})
	setInput(app, "7")
	model.Update(tea.KeyMsg{Type: tea.KeyEsc})

	if _, ok := model.Current().(*listScreen); !ok {
		t.Fatalf("expected listScreen, got %T", model.Current())
	}
	if len(recorder.saved) != 0 || app.cfg.Archive.UnusedTaskDays != config.DefaultUnusedTaskDays {
		t.Fatalf("cancel must not save: saved=%+v cfg=%+v", recorder.saved, app.cfg)
	}
}

func TestEditNotificationSoundFile(t *testing.T) {
	t.Parallel()

	cfg := config.Default()
	cfg.NotificationSoundFile = "/tmp/legacy.wav"

	recorder := &saveRecorder{}
	app, model := newTestModel(cfg, recorder)

	if view := model.View(); !strings.Contains(view, "/tmp/legacy.wav") {
		t.Fatalf("legacy sound file should be shown: %s", view)
	}

	model.Update(tea.KeyMsg{Type: tea.KeyDown})
	model.Update(tea.KeyMsg{Type: tea.KeyEnter})
	if got := app.input.Value(); got != "/tmp/legacy.wav" {
		t.Fatalf("edit field should start with current value, got %q", got)
	}

	setInput(app, "")
	model.Update(tea.KeyMsg{Type: tea.KeyEnter})

	if len(recorder.saved) != 1 {
		t.Fatalf("expected one save, got %+v", recorder.saved)
	}
	if got := recorder.saved[0].NotificationSoundPath(); got != "" {
		t.Fatalf("sound file should be cleared, got %q", got)
	}
	if view := model.View(); !strings.Contains(view, "通知音ファイル: なし") {
		t.Fatalf("cleared sound file should be shown as none: %s", view)
	}
}

func TestListEscReturnsHome(t *testing.T) {
	t.Parallel()

	app, model := newTestModel(config.Default(), &saveRecorder{})
	model.Update(tea.KeyMsg{Type: tea.KeyEsc})

	if app.result.Action != ActionReturnHome {
		t.Fatalf("expected %q, got %q", ActionReturnHome, app.result.Action)
	}
}

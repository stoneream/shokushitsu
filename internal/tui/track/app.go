package track

import (
	"context"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/stoneream/shokushitsu/internal/storage/sqlite"
	"github.com/stoneream/shokushitsu/internal/tui/lib"
	"github.com/stoneream/shokushitsu/internal/tui/theme"
)

const (
	forceQuitWindow    = 5 * time.Second
	remindInterval     = 25 * time.Minute
	continueTimeout    = 15 * time.Minute
	notifyTitlePrompt  = "お仕事してるかね？"
	notifyTitleKeepRun = "shoku"
)

var (
	styleTitle       = lipgloss.NewStyle().Bold(true).Foreground(theme.Primary)
	styleCursor      = lipgloss.NewStyle().Bold(true).Foreground(theme.Accent)
	styleProjectName = lipgloss.NewStyle().Foreground(theme.Primary)
	styleTaskName    = lipgloss.NewStyle().Foreground(theme.Accent)
	styleNewAction   = lipgloss.NewStyle().Bold(true).Foreground(theme.Attention)
	styleNotice      = lipgloss.NewStyle().Foreground(theme.Attention)
	styleMuted       = lipgloss.NewStyle().Foreground(theme.Muted)
)

type Action string

const (
	ActionQuit       Action = "quit"
	ActionReturnHome Action = "return_home"
)

type Result struct {
	Action  Action
	Message string
}

func Run(ctx context.Context, store *sqlite.Store, notificationSoundPath string) (Result, error) {
	app, initialScreen, err := newApp(ctx, store, notificationSoundPath)
	if err != nil {
		return Result{}, err
	}

	return run(app, initialScreen)
}

// RunArchive starts from the archived task list. Selecting a task restores it
// and starts tracking.
func RunArchive(ctx context.Context, store *sqlite.Store, notificationSoundPath string) (Result, error) {
	app, initialScreen, err := newArchiveApp(ctx, store, notificationSoundPath)
	if err != nil {
		return Result{}, err
	}

	return run(app, initialScreen)
}

func run(app *appState, initialScreen lib.Screen) (Result, error) {
	model := lib.New(initialScreen, nil)
	if _, err := tea.NewProgram(model, tea.WithAltScreen()).Run(); err != nil {
		return Result{}, err
	}
	if app.runErr != nil {
		return Result{}, app.runErr
	}

	return app.result, nil
}

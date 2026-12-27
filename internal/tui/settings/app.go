package settings

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/stoneream/shokushitsu/internal/config"
	"github.com/stoneream/shokushitsu/internal/tui/lib"
	"github.com/stoneream/shokushitsu/internal/tui/theme"
)

type Action string

const (
	ActionQuit       Action = "quit"
	ActionReturnHome Action = "return_home"
)

type Result struct {
	Action Action
}

var (
	styleTitle  = lipgloss.NewStyle().Bold(true).Foreground(theme.Primary)
	styleCursor = lipgloss.NewStyle().Bold(true).Foreground(theme.Accent)
	styleLabel  = lipgloss.NewStyle().Foreground(theme.Primary)
	styleValue  = lipgloss.NewStyle().Foreground(theme.Accent)
	styleGuide  = lipgloss.NewStyle().Foreground(theme.Muted)
	styleNotice = lipgloss.NewStyle().Foreground(theme.Attention)
)

// SaveFunc persists the config. It is called each time a setting is changed.
type SaveFunc func(config.Config) error

// item is one editable setting. Add an entry to items to expose a new setting.
type item struct {
	label string
	help  string
	// display renders the current value in the list.
	display func(config.Config) string
	// raw is the initial text of the edit field.
	raw func(config.Config) string
	// apply parses input and returns the updated config.
	apply func(config.Config, string) (config.Config, error)
}

func items() []item {
	return []item{
		{
			label: "自動アーカイブまでの日数",
			help:  fmt.Sprintf("この日数以上使われていないタスクを、track 開始時にアーカイブします。0 で無効、最大 %d です。", config.MaxUnusedTaskDays),
			display: func(cfg config.Config) string {
				if cfg.Archive.UnusedTaskDays == 0 {
					return "無効"
				}
				return fmt.Sprintf("%d 日", cfg.Archive.UnusedTaskDays)
			},
			raw: func(cfg config.Config) string {
				return strconv.Itoa(cfg.Archive.UnusedTaskDays)
			},
			apply: func(cfg config.Config, input string) (config.Config, error) {
				days, err := strconv.Atoi(strings.TrimSpace(input))
				if err != nil || days < 0 || days > config.MaxUnusedTaskDays {
					return cfg, fmt.Errorf("0 以上 %d 以下の整数で入力してください", config.MaxUnusedTaskDays)
				}
				cfg.Archive.UnusedTaskDays = days
				return cfg, nil
			},
		},
		{
			label: "通知音ファイル",
			help:  "空にすると通知音を鳴らしません。相対パスは設定ファイルのディレクトリが基準です。",
			display: func(cfg config.Config) string {
				if path := cfg.NotificationSoundPath(); path != "" {
					return path
				}
				return "なし"
			},
			raw: func(cfg config.Config) string {
				return cfg.NotificationSoundPath()
			},
			apply: func(cfg config.Config, input string) (config.Config, error) {
				cfg.Notification.SoundFile = strings.TrimSpace(input)
				cfg.NotificationSoundFile = ""
				return cfg, nil
			},
		},
	}
}

type appState struct {
	cfg    config.Config
	save   SaveFunc
	items  []item
	cursor int
	input  textinput.Model
	notice string
	result Result
}

func newApp(cfg config.Config, save SaveFunc) *appState {
	input := textinput.New()
	input.Prompt = "> "
	input.CharLimit = 1000

	return &appState{
		cfg:    cfg,
		save:   save,
		items:  items(),
		input:  input,
		result: Result{Action: ActionQuit},
	}
}

func Run(cfg config.Config, save SaveFunc) (Result, error) {
	app := newApp(cfg, save)

	model := lib.New(newListScreen(app), nil)
	if _, err := tea.NewProgram(model, tea.WithAltScreen()).Run(); err != nil {
		return Result{}, err
	}

	return app.result, nil
}

type listScreen struct {
	app *appState
}

func newListScreen(app *appState) *listScreen {
	return &listScreen{app: app}
}

func (screen *listScreen) Init(lib.Navigator) tea.Cmd {
	return nil
}

func (screen *listScreen) Update(msg tea.Msg, nav lib.Navigator) tea.Cmd {
	keyMsg, ok := msg.(tea.KeyMsg)
	if !ok {
		return nil
	}

	switch keyMsg.String() {
	case "ctrl+c":
		screen.app.result = Result{Action: ActionQuit}
		return nav.Quit()
	case "esc":
		screen.app.result = Result{Action: ActionReturnHome}
		return nav.Quit()
	case "up", "k":
		if screen.app.cursor > 0 {
			screen.app.cursor--
		}
	case "down", "j":
		if screen.app.cursor < len(screen.app.items)-1 {
			screen.app.cursor++
		}
	case "enter":
		selected := screen.app.items[screen.app.cursor]
		screen.app.input.SetValue(selected.raw(screen.app.cfg))
		screen.app.input.CursorEnd()
		screen.app.notice = ""
		return nav.Replace(newEditScreen(screen.app))
	}

	return nil
}

func (screen *listScreen) View() string {
	var builder strings.Builder
	builder.WriteString(styleTitle.Render("設定"))
	builder.WriteString("\n\n")

	for index, setting := range screen.app.items {
		cursor := "  "
		if index == screen.app.cursor {
			cursor = styleCursor.Render("> ")
		}
		builder.WriteString(fmt.Sprintf(
			"%s%s: %s\n",
			cursor,
			styleLabel.Render(setting.label),
			styleValue.Render(setting.display(screen.app.cfg)),
		))
	}

	if screen.app.notice != "" {
		builder.WriteString("\n" + styleNotice.Render(screen.app.notice) + "\n")
	}

	builder.WriteString("\n" + styleGuide.Render("Enter: 変更  ↑/↓: 移動  Esc: 戻る  Ctrl+C: 終了"))
	return builder.String()
}

type editScreen struct {
	app *appState
}

func newEditScreen(app *appState) *editScreen {
	return &editScreen{app: app}
}

func (screen *editScreen) Init(lib.Navigator) tea.Cmd {
	return screen.app.input.Focus()
}

func (screen *editScreen) Update(msg tea.Msg, nav lib.Navigator) tea.Cmd {
	if keyMsg, ok := msg.(tea.KeyMsg); ok {
		switch keyMsg.String() {
		case "ctrl+c":
			screen.app.result = Result{Action: ActionQuit}
			return nav.Quit()
		case "esc":
			screen.app.input.Blur()
			screen.app.notice = ""
			return nav.Replace(newListScreen(screen.app))
		case "enter":
			selected := screen.app.items[screen.app.cursor]
			updated, err := selected.apply(screen.app.cfg, screen.app.input.Value())
			if err != nil {
				screen.app.notice = err.Error()
				return nil
			}
			if err := screen.app.save(updated); err != nil {
				screen.app.notice = fmt.Sprintf("保存に失敗しました: %v", err)
				return nil
			}

			screen.app.cfg = updated
			screen.app.input.Blur()
			screen.app.notice = fmt.Sprintf("%s を保存しました。", selected.label)
			return nav.Replace(newListScreen(screen.app))
		}
	}

	var cmd tea.Cmd
	screen.app.input, cmd = screen.app.input.Update(msg)
	return cmd
}

func (screen *editScreen) View() string {
	selected := screen.app.items[screen.app.cursor]

	var builder strings.Builder
	builder.WriteString(styleTitle.Render("設定: " + selected.label))
	builder.WriteString("\n\n")
	builder.WriteString(styleGuide.Render(selected.help))
	builder.WriteString("\n\n")
	builder.WriteString(screen.app.input.View())

	if screen.app.notice != "" {
		builder.WriteString("\n\n" + styleNotice.Render(screen.app.notice))
	}

	builder.WriteString("\n\n" + styleGuide.Render("Enter: 保存  Esc: キャンセル  Ctrl+C: 終了"))
	return builder.String()
}

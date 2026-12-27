package track

import (
	"fmt"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/stoneream/shokushitsu/internal/tui/lib"
)

const archiveDateLayout = "2006-01-02"

type archiveSelectScreen struct {
	app *appState
}

func newArchiveSelectScreen(app *appState) *archiveSelectScreen {
	return &archiveSelectScreen{app: app}
}

func (screen *archiveSelectScreen) Init(lib.Navigator) tea.Cmd {
	screen.app.archiveSelect.filter.Focus()
	return nil
}

func (screen *archiveSelectScreen) Update(msg tea.Msg, nav lib.Navigator) tea.Cmd {
	switch typedMsg := msg.(type) {
	case tea.WindowSizeMsg:
		screen.app.windowHeight = typedMsg.Height
		return nil
	case tea.KeyMsg:
		// j/k are not bound to cursor movement: they must reach the search filter.
		switch typedMsg.String() {
		case "ctrl+c":
			return nav.Quit()
		case "esc":
			screen.app.notice = ""
			screen.app.result = Result{Action: ActionReturnHome}
			return nav.Quit()
		case "up":
			screen.app.archiveSelect.cursor--
			screen.app.clampArchiveCursor()
			return nil
		case "down":
			screen.app.archiveSelect.cursor++
			screen.app.clampArchiveCursor()
			return nil
		case "enter":
			tasks := screen.app.filteredArchivedTasks()
			if len(tasks) == 0 {
				return nil
			}

			if err := screen.app.restoreAndStartSession(tasks[screen.app.archiveSelect.cursor]); err != nil {
				screen.app.runErr = err
				return nav.Quit()
			}
			return nav.Replace(newTrackingScreen(screen.app))
		}
	}

	var cmd tea.Cmd
	screen.app.archiveSelect.filter, cmd = screen.app.archiveSelect.filter.Update(msg)
	screen.app.clampArchiveCursor()
	return cmd
}

func (screen *archiveSelectScreen) View() string {
	tasks := screen.app.filteredArchivedTasks()
	pagination := lib.Paginate(len(tasks), screen.app.archiveSelect.cursor, screen.app.windowHeight, screen.reservedLines())

	var builder strings.Builder
	builder.WriteString(styleTitle.Render("アーカイブ済みタスク"))
	builder.WriteString("\n\n")
	builder.WriteString(screen.app.archiveSelect.filter.View())
	builder.WriteString("\n\n")

	if len(screen.app.archivedTasks) == 0 {
		builder.WriteString("アーカイブ済みタスクはありません。\n")
	} else if len(tasks) == 0 {
		builder.WriteString("条件に一致するタスクはありません。\n")
	}

	for index := pagination.Start; index < pagination.End; index++ {
		archivedTask := tasks[index]
		cursor := "  "
		if index == screen.app.archiveSelect.cursor {
			cursor = styleCursor.Render("> ")
		}

		builder.WriteString(fmt.Sprintf(
			"%s[%s] %s  %s",
			cursor,
			styleProjectName.Render(archivedTask.ProjectName),
			styleTaskName.Render(archivedTask.TaskName),
			styleMuted.Render(fmt.Sprintf(
				"(最終使用: %s / アーカイブ: %s)",
				formatOptionalDate(archivedTask.LastUsedAt),
				archivedTask.ArchivedAt.Local().Format(archiveDateLayout),
			)),
		) + "\n")
	}

	if screen.app.notice != "" {
		builder.WriteString("\n" + styleNotice.Render(screen.app.notice) + "\n")
	}

	builder.WriteString("\n" + screen.guide(pagination, len(tasks)))
	return builder.String()
}

func (screen *archiveSelectScreen) reservedLines() int {
	if screen.app.notice != "" {
		return 8
	}
	return 6
}

func (screen *archiveSelectScreen) guide(pagination lib.Pagination, total int) string {
	guide := "Enter: 復元して開始  ↑/↓: 移動  Esc: 戻る  Ctrl+C: 終了"
	status := pagination.StatusLabel(total)
	if status == "" {
		return guide
	}
	return fmt.Sprintf("%s  (%s)", guide, status)
}

func formatOptionalDate(value *time.Time) string {
	if value == nil {
		return "なし"
	}
	return value.Local().Format(archiveDateLayout)
}

package track

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/textinput"
	"github.com/stoneream/shokushitsu/internal/storage/sqlite"
	"github.com/stoneream/shokushitsu/internal/tui/lib"
)

type tickMsg struct {
	at time.Time
}

type taskChoice struct {
	isNew bool
	task  sqlite.RecentTask
}

type projectChoice struct {
	isNew   bool
	project sqlite.Project
}

type taskSelectState struct {
	filter textinput.Model
	cursor int
}

type projectSelectState struct {
	cursor int
}

type newProjectState struct {
	input textinput.Model
}

type newTaskState struct {
	input textinput.Model
}

type trackingState struct {
	now                  time.Time
	task                 string
	project              string
	lastPromptMinute     int
	hasPrompted          bool
	continueCheckActive  bool
	continueCheckDueTime time.Time
	firstCtrlCAt         time.Time
}

type appState struct {
	ctx   context.Context
	store *sqlite.Store

	tasks            []sqlite.RecentTask
	archivedTasks    []sqlite.ArchivedTask
	projects         []sqlite.Project
	windowHeight     int
	selectedProject  *sqlite.Project
	taskSelect       taskSelectState
	archiveSelect    taskSelectState
	projectSelect    projectSelectState
	newProject       newProjectState
	newTask          newTaskState
	currentSession   *sqlite.Session
	tracking         trackingState
	notice           string
	result           Result
	runErr           error
	notificationPath string
}

func newApp(ctx context.Context, store *sqlite.Store, notificationSoundPath string) (*appState, lib.Screen, error) {
	app := newAppState(ctx, store, notificationSoundPath)

	if err := app.loadRecentTasks(); err != nil {
		return nil, nil, err
	}

	initialScreen := lib.Screen(newTaskSelectScreen(app))
	if len(app.tasks) == 0 {
		if err := app.loadProjects(); err != nil {
			return nil, nil, err
		}
		if err := app.loadArchivedTasks(); err != nil {
			return nil, nil, err
		}
		if len(app.archivedTasks) > 0 {
			app.notice = "表示できるタスクがないため、新規作成から開始します。アーカイブ済みタスクはホームの archive から確認できます。"
		} else {
			app.notice = "タスクが未登録のため、新規作成から開始します。"
		}
		initialScreen = newProjectSelectScreen(app)
	}

	return app, initialScreen, nil
}

// newArchiveApp starts from the archived task list.
func newArchiveApp(ctx context.Context, store *sqlite.Store, notificationSoundPath string) (*appState, lib.Screen, error) {
	app := newAppState(ctx, store, notificationSoundPath)

	if err := app.loadArchivedTasks(); err != nil {
		return nil, nil, err
	}

	return app, newArchiveSelectScreen(app), nil
}

func newTaskFilter() textinput.Model {
	filter := textinput.New()
	filter.Prompt = "検索> "
	filter.Placeholder = "タスク名・プロジェクト名で絞り込み"
	filter.Focus()
	filter.CharLimit = 200
	return filter
}

func newAppState(ctx context.Context, store *sqlite.Store, notificationSoundPath string) *appState {
	projectInput := textinput.New()
	projectInput.Prompt = "プロジェクト名> "
	projectInput.CharLimit = 200

	taskInput := textinput.New()
	taskInput.Prompt = "タスク名> "
	taskInput.CharLimit = 200

	return &appState{
		ctx:   ctx,
		store: store,
		result: Result{
			Action: ActionQuit,
		},
		taskSelect: taskSelectState{
			filter: newTaskFilter(),
		},
		archiveSelect: taskSelectState{
			filter: newTaskFilter(),
		},
		newProject: newProjectState{
			input: projectInput,
		},
		newTask: newTaskState{
			input: taskInput,
		},
		notificationPath: notificationSoundPath,
	}
}

func (app *appState) loadRecentTasks() error {
	tasks, err := app.store.ListRecentTasks(app.ctx)
	if err != nil {
		return fmt.Errorf("load recent tasks: %w", err)
	}
	app.tasks = tasks
	app.clampTaskCursor()
	return nil
}

func (app *appState) loadArchivedTasks() error {
	tasks, err := app.store.ListArchivedTasks(app.ctx)
	if err != nil {
		return fmt.Errorf("load archived tasks: %w", err)
	}
	app.archivedTasks = tasks
	app.clampArchiveCursor()
	return nil
}

func (app *appState) loadProjects() error {
	projects, err := app.store.ListProjects(app.ctx)
	if err != nil {
		return fmt.Errorf("load projects: %w", err)
	}
	app.projects = projects
	app.clampProjectCursor()
	return nil
}

func (app *appState) filteredTaskChoices() []taskChoice {
	query := strings.TrimSpace(strings.ToLower(app.taskSelect.filter.Value()))
	choices := []taskChoice{{isNew: true}}

	for _, recentTask := range app.tasks {
		if query == "" {
			choices = append(choices, taskChoice{task: recentTask})
			continue
		}

		searchTarget := strings.ToLower(recentTask.ProjectName + " " + recentTask.TaskName)
		if strings.Contains(searchTarget, query) {
			choices = append(choices, taskChoice{task: recentTask})
		}
	}

	return choices
}

func (app *appState) filteredArchivedTasks() []sqlite.ArchivedTask {
	query := strings.TrimSpace(strings.ToLower(app.archiveSelect.filter.Value()))
	if query == "" {
		return app.archivedTasks
	}

	tasks := make([]sqlite.ArchivedTask, 0, len(app.archivedTasks))
	for _, archivedTask := range app.archivedTasks {
		searchTarget := strings.ToLower(archivedTask.ProjectName + " " + archivedTask.TaskName)
		if strings.Contains(searchTarget, query) {
			tasks = append(tasks, archivedTask)
		}
	}

	return tasks
}

func (app *appState) clampArchiveCursor() {
	maxCursor := len(app.filteredArchivedTasks()) - 1
	if app.archiveSelect.cursor > maxCursor {
		app.archiveSelect.cursor = maxCursor
	}
	if app.archiveSelect.cursor < 0 {
		app.archiveSelect.cursor = 0
	}
}

// restoreAndStartSession unarchives the task and starts a session for it.
func (app *appState) restoreAndStartSession(archivedTask sqlite.ArchivedTask) error {
	if _, err := app.store.UnarchiveTask(app.ctx, archivedTask.TaskID); err != nil {
		return fmt.Errorf("restore task: %w", err)
	}

	return app.startSession(archivedTask.ProjectID, archivedTask.TaskID, archivedTask.ProjectName, archivedTask.TaskName)
}

func (app *appState) projectChoices() []projectChoice {
	choices := []projectChoice{{isNew: true}}
	for _, project := range app.projects {
		choices = append(choices, projectChoice{project: project})
	}
	return choices
}

func (app *appState) clampTaskCursor() {
	maxCursor := len(app.filteredTaskChoices()) - 1
	if maxCursor < 0 {
		app.taskSelect.cursor = 0
		return
	}
	if app.taskSelect.cursor < 0 {
		app.taskSelect.cursor = 0
	}
	if app.taskSelect.cursor > maxCursor {
		app.taskSelect.cursor = maxCursor
	}
}

func (app *appState) clampProjectCursor() {
	maxCursor := len(app.projectChoices()) - 1
	if maxCursor < 0 {
		app.projectSelect.cursor = 0
		return
	}
	if app.projectSelect.cursor < 0 {
		app.projectSelect.cursor = 0
	}
	if app.projectSelect.cursor > maxCursor {
		app.projectSelect.cursor = maxCursor
	}
}

func (app *appState) startSession(projectID, taskID int64, projectName, taskName string) error {
	now := time.Now().UTC()
	session, err := app.store.StartSession(app.ctx, projectID, taskID, now)
	if err != nil {
		return fmt.Errorf("start session: %w", err)
	}

	app.currentSession = &session
	app.tracking.now = now
	app.tracking.project = projectName
	app.tracking.task = taskName
	app.tracking.lastPromptMinute = 0
	app.tracking.hasPrompted = false
	app.tracking.continueCheckActive = false
	app.tracking.continueCheckDueTime = time.Time{}
	app.tracking.firstCtrlCAt = time.Time{}
	app.notice = ""
	return nil
}

func (app *appState) resetTracking() {
	app.currentSession = nil
	app.tracking.now = time.Time{}
	app.tracking.task = ""
	app.tracking.project = ""
	app.tracking.lastPromptMinute = 0
	app.tracking.hasPrompted = false
	app.tracking.continueCheckActive = false
	app.tracking.continueCheckDueTime = time.Time{}
	app.tracking.firstCtrlCAt = time.Time{}
}

func (app *appState) shouldTriggerContinueCheck() bool {
	if app.currentSession == nil || app.tracking.continueCheckActive {
		return false
	}

	elapsedMinutes := int(app.tracking.now.Sub(app.currentSession.StartedAt).Minutes())
	if elapsedMinutes <= 0 {
		return false
	}

	intervalMinutes := int(remindInterval / time.Minute)
	if elapsedMinutes%intervalMinutes != 0 {
		return false
	}

	if app.tracking.hasPrompted && elapsedMinutes == app.tracking.lastPromptMinute {
		return false
	}

	app.tracking.lastPromptMinute = elapsedMinutes
	app.tracking.hasPrompted = true
	return true
}

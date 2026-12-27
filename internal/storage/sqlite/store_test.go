package sqlite

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestOpenAppliesPragmasAndMigrations(t *testing.T) {
	t.Parallel()

	store := openTestStore(t)
	defer func() {
		_ = store.Close()
	}()

	ctx := context.Background()

	assertTableExists(t, store, "schema_migrations")
	assertTableExists(t, store, "projects")
	assertTableExists(t, store, "tasks")
	assertTableExists(t, store, "sessions")

	var foreignKeys int
	if err := store.db.QueryRowContext(ctx, "PRAGMA foreign_keys;").Scan(&foreignKeys); err != nil {
		t.Fatalf("read pragma foreign_keys: %v", err)
	}
	if foreignKeys != 1 {
		t.Fatalf("unexpected foreign_keys pragma: got %d", foreignKeys)
	}

	var journalMode string
	if err := store.db.QueryRowContext(ctx, "PRAGMA journal_mode;").Scan(&journalMode); err != nil {
		t.Fatalf("read pragma journal_mode: %v", err)
	}
	if journalMode != "wal" {
		t.Fatalf("unexpected journal_mode pragma: got %s", journalMode)
	}
}

func TestRepositoryFlow(t *testing.T) {
	t.Parallel()

	store := openTestStore(t)
	defer func() {
		_ = store.Close()
	}()

	ctx := context.Background()

	project, err := store.GetOrCreateProject(ctx, "project-a")
	if err != nil {
		t.Fatalf("GetOrCreateProject failed: %v", err)
	}

	project2, err := store.GetOrCreateProject(ctx, "project-a")
	if err != nil {
		t.Fatalf("GetOrCreateProject second call failed: %v", err)
	}
	if project.ID != project2.ID {
		t.Fatalf("project ID mismatch: %d != %d", project.ID, project2.ID)
	}

	task, err := store.GetOrCreateTask(ctx, project.ID, "task-a")
	if err != nil {
		t.Fatalf("GetOrCreateTask failed: %v", err)
	}

	task2, err := store.GetOrCreateTask(ctx, project.ID, "task-a")
	if err != nil {
		t.Fatalf("GetOrCreateTask second call failed: %v", err)
	}
	if task.ID != task2.ID {
		t.Fatalf("task ID mismatch: %d != %d", task.ID, task2.ID)
	}

	start1 := time.Unix(1_700_000_000, 0).UTC()
	session1, err := store.StartSession(ctx, project.ID, task.ID, start1)
	if err != nil {
		t.Fatalf("StartSession #1 failed: %v", err)
	}

	start2 := time.Unix(1_700_000_600, 0).UTC()
	session2, err := store.StartSession(ctx, project.ID, task.ID, start2)
	if err != nil {
		t.Fatalf("StartSession #2 failed: %v", err)
	}

	active, err := store.GetActiveSessions(ctx)
	if err != nil {
		t.Fatalf("GetActiveSessions failed: %v", err)
	}
	if len(active) != 2 {
		t.Fatalf("unexpected active session count: got %d", len(active))
	}

	end1 := time.Unix(1_700_000_900, 0).UTC()
	if err := store.EndSession(ctx, session1.ID, end1); err != nil {
		t.Fatalf("EndSession failed: %v", err)
	}

	active, err = store.GetActiveSessions(ctx)
	if err != nil {
		t.Fatalf("GetActiveSessions after end failed: %v", err)
	}
	if len(active) != 1 || active[0].ID != session2.ID {
		t.Fatalf("unexpected active sessions after end: %+v", active)
	}

	items, err := store.ListSessionsByRange(
		ctx,
		time.Unix(1_699_999_000, 0).UTC(),
		time.Unix(1_700_010_000, 0).UTC(),
	)
	if err != nil {
		t.Fatalf("ListSessionsByRange failed: %v", err)
	}
	if len(items) != 2 {
		t.Fatalf("unexpected range result count: got %d", len(items))
	}
}

func TestEndSessionErrors(t *testing.T) {
	t.Parallel()

	store := openTestStore(t)
	defer func() {
		_ = store.Close()
	}()

	ctx := context.Background()

	project, err := store.GetOrCreateProject(ctx, "project-a")
	if err != nil {
		t.Fatalf("GetOrCreateProject failed: %v", err)
	}
	task, err := store.GetOrCreateTask(ctx, project.ID, "task-a")
	if err != nil {
		t.Fatalf("GetOrCreateTask failed: %v", err)
	}
	session, err := store.StartSession(ctx, project.ID, task.ID, time.Now().UTC())
	if err != nil {
		t.Fatalf("StartSession failed: %v", err)
	}

	if err := store.EndSession(ctx, session.ID, time.Now().UTC()); err != nil {
		t.Fatalf("EndSession first call failed: %v", err)
	}

	err = store.EndSession(ctx, session.ID, time.Now().UTC())
	if !errors.Is(err, ErrSessionAlreadyEnded) {
		t.Fatalf("expected ErrSessionAlreadyEnded, got %v", err)
	}

	err = store.EndSession(ctx, 999999, time.Now().UTC())
	if !errors.Is(err, ErrSessionNotFound) {
		t.Fatalf("expected ErrSessionNotFound, got %v", err)
	}
}

func TestListProjectsAndRecentTasks(t *testing.T) {
	t.Parallel()

	store := openTestStore(t)
	defer func() {
		_ = store.Close()
	}()

	ctx := context.Background()

	projectA, err := store.GetOrCreateProject(ctx, "alpha")
	if err != nil {
		t.Fatalf("GetOrCreateProject alpha failed: %v", err)
	}
	projectB, err := store.GetOrCreateProject(ctx, "beta")
	if err != nil {
		t.Fatalf("GetOrCreateProject beta failed: %v", err)
	}

	taskA, err := store.GetOrCreateTask(ctx, projectA.ID, "task-a")
	if err != nil {
		t.Fatalf("GetOrCreateTask task-a failed: %v", err)
	}
	_, err = store.GetOrCreateTask(ctx, projectB.ID, "task-b")
	if err != nil {
		t.Fatalf("GetOrCreateTask task-b failed: %v", err)
	}

	session, err := store.StartSession(ctx, projectA.ID, taskA.ID, time.Unix(1_700_001_000, 0).UTC())
	if err != nil {
		t.Fatalf("StartSession failed: %v", err)
	}
	if err := store.EndSession(ctx, session.ID, time.Unix(1_700_001_600, 0).UTC()); err != nil {
		t.Fatalf("EndSession failed: %v", err)
	}

	projects, err := store.ListProjects(ctx)
	if err != nil {
		t.Fatalf("ListProjects failed: %v", err)
	}
	if len(projects) != 2 {
		t.Fatalf("unexpected project count: got %d", len(projects))
	}
	if projects[0].Name != "alpha" || projects[1].Name != "beta" {
		t.Fatalf("unexpected project order: %+v", projects)
	}

	tasks, err := store.ListRecentTasks(ctx)
	if err != nil {
		t.Fatalf("ListRecentTasks failed: %v", err)
	}
	if len(tasks) != 2 {
		t.Fatalf("unexpected task count: got %d", len(tasks))
	}
	if tasks[0].TaskName != "task-a" {
		t.Fatalf("unexpected first task: %+v", tasks[0])
	}
	if tasks[0].UseCount != 1 || tasks[0].LastUsedAt == nil {
		t.Fatalf("unexpected first task usage: %+v", tasks[0])
	}
	if tasks[1].TaskName != "task-b" {
		t.Fatalf("unexpected second task: %+v", tasks[1])
	}
	if tasks[1].UseCount != 0 || tasks[1].LastUsedAt != nil {
		t.Fatalf("unexpected second task usage: %+v", tasks[1])
	}
}

func TestDailySummaryByStartedRange(t *testing.T) {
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
	taskA, err := store.GetOrCreateTask(ctx, project.ID, "task-a")
	if err != nil {
		t.Fatalf("GetOrCreateTask task-a failed: %v", err)
	}
	taskB, err := store.GetOrCreateTask(ctx, project.ID, "task-b")
	if err != nil {
		t.Fatalf("GetOrCreateTask task-b failed: %v", err)
	}

	loc := time.FixedZone("JST", 9*60*60)
	from := time.Date(2026, 3, 6, 0, 0, 0, 0, loc)
	to := from.AddDate(0, 0, 1)

	sessionA1, err := store.StartSession(ctx, project.ID, taskA.ID, time.Date(2026, 3, 6, 9, 0, 0, 0, loc).UTC())
	if err != nil {
		t.Fatalf("StartSession task-a #1 failed: %v", err)
	}
	if err := store.EndSession(ctx, sessionA1.ID, time.Date(2026, 3, 6, 10, 30, 0, 0, loc).UTC()); err != nil {
		t.Fatalf("EndSession task-a #1 failed: %v", err)
	}

	sessionA2, err := store.StartSession(ctx, project.ID, taskA.ID, time.Date(2026, 3, 6, 11, 0, 0, 0, loc).UTC())
	if err != nil {
		t.Fatalf("StartSession task-a #2 failed: %v", err)
	}
	if err := store.EndSession(ctx, sessionA2.ID, time.Date(2026, 3, 6, 12, 0, 0, 0, loc).UTC()); err != nil {
		t.Fatalf("EndSession task-a #2 failed: %v", err)
	}

	_, err = store.StartSession(ctx, project.ID, taskA.ID, time.Date(2026, 3, 6, 13, 0, 0, 0, loc).UTC())
	if err != nil {
		t.Fatalf("StartSession task-a active failed: %v", err)
	}

	sessionB1, err := store.StartSession(ctx, project.ID, taskB.ID, time.Date(2026, 3, 6, 15, 0, 0, 0, loc).UTC())
	if err != nil {
		t.Fatalf("StartSession task-b #1 failed: %v", err)
	}
	if err := store.EndSession(ctx, sessionB1.ID, time.Date(2026, 3, 6, 15, 20, 0, 0, loc).UTC()); err != nil {
		t.Fatalf("EndSession task-b #1 failed: %v", err)
	}

	sessionOutside, err := store.StartSession(ctx, project.ID, taskB.ID, time.Date(2026, 3, 7, 9, 0, 0, 0, loc).UTC())
	if err != nil {
		t.Fatalf("StartSession outside range failed: %v", err)
	}
	if err := store.EndSession(ctx, sessionOutside.ID, time.Date(2026, 3, 7, 10, 0, 0, 0, loc).UTC()); err != nil {
		t.Fatalf("EndSession outside range failed: %v", err)
	}

	items, err := store.ListDailySummaryItemsByStartedRange(ctx, from, to)
	if err != nil {
		t.Fatalf("ListDailySummaryItemsByStartedRange failed: %v", err)
	}
	if len(items) != 2 {
		t.Fatalf("unexpected summary item count: got %d", len(items))
	}

	if items[0].ProjectName != "alpha" || items[0].TaskName != "task-a" {
		t.Fatalf("unexpected first item: %+v", items[0])
	}
	if items[0].SessionCount != 2 || items[0].DurationSeconds != 9000 {
		t.Fatalf("unexpected first item aggregate: %+v", items[0])
	}

	if items[1].ProjectName != "alpha" || items[1].TaskName != "task-b" {
		t.Fatalf("unexpected second item: %+v", items[1])
	}
	if items[1].SessionCount != 1 || items[1].DurationSeconds != 1200 {
		t.Fatalf("unexpected second item aggregate: %+v", items[1])
	}

	unfinished, err := store.CountUnfinishedSessionsByStartedRange(ctx, from, to)
	if err != nil {
		t.Fatalf("CountUnfinishedSessionsByStartedRange failed: %v", err)
	}
	if unfinished != 1 {
		t.Fatalf("unexpected unfinished count: got %d", unfinished)
	}
}

func TestListSessionStartedDates(t *testing.T) {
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

	loc := time.FixedZone("JST", 9*60*60)
	starts := []time.Time{
		time.Date(2026, 3, 6, 10, 0, 0, 0, loc),
		time.Date(2026, 3, 5, 9, 0, 0, 0, loc),
		time.Date(2026, 3, 6, 14, 0, 0, 0, loc),
		time.Date(2026, 3, 4, 23, 59, 0, 0, loc),
	}
	for _, startedAt := range starts {
		session, err := store.StartSession(ctx, project.ID, task.ID, startedAt.UTC())
		if err != nil {
			t.Fatalf("StartSession failed: %v", err)
		}
		if err := store.EndSession(ctx, session.ID, startedAt.Add(30*time.Minute).UTC()); err != nil {
			t.Fatalf("EndSession failed: %v", err)
		}
	}

	dates, err := store.ListSessionStartedDates(ctx, loc)
	if err != nil {
		t.Fatalf("ListSessionStartedDates failed: %v", err)
	}
	if len(dates) != 3 {
		t.Fatalf("unexpected date count: got %d", len(dates))
	}

	got := []string{dates[0].Format("2006-01-02"), dates[1].Format("2006-01-02"), dates[2].Format("2006-01-02")}
	want := []string{"2026-03-06", "2026-03-05", "2026-03-04"}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("unexpected date order at %d: got %s, want %s", i, got[i], want[i])
		}
	}
}

func openTestStore(t *testing.T) *Store {
	t.Helper()

	path := filepath.Join(t.TempDir(), "test.db")
	store, err := Open(path)
	if err != nil {
		t.Fatalf("Open failed: %v", err)
	}
	return store
}

func assertTableExists(t *testing.T, store *Store, name string) {
	t.Helper()

	ctx := context.Background()
	const q = `SELECT 1 FROM sqlite_master WHERE type='table' AND name = ? LIMIT 1`

	var value int
	if err := store.db.QueryRowContext(ctx, q, name).Scan(&value); err != nil {
		t.Fatalf("table %s not found: %v", name, err)
	}
}

func TestArchiveUnusedTasks(t *testing.T) {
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

	newTask := func(name string) Task {
		t.Helper()
		task, err := store.GetOrCreateTask(ctx, project.ID, name)
		if err != nil {
			t.Fatalf("GetOrCreateTask %s failed: %v", name, err)
		}
		return task
	}
	addSession := func(task Task, startedAt time.Time, endedAt *time.Time) {
		t.Helper()
		session, err := store.StartSession(ctx, project.ID, task.ID, startedAt)
		if err != nil {
			t.Fatalf("StartSession failed: %v", err)
		}
		if endedAt != nil {
			if err := store.EndSession(ctx, session.ID, *endedAt); err != nil {
				t.Fatalf("EndSession failed: %v", err)
			}
		}
	}
	setCreatedAt := func(task Task, createdAt time.Time) {
		t.Helper()
		if _, err := store.db.ExecContext(ctx, `UPDATE tasks SET created_at = ? WHERE id = ?`, createdAt.Unix(), task.ID); err != nil {
			t.Fatalf("update created_at failed: %v", err)
		}
	}

	cutoff := time.Date(2026, 3, 1, 0, 0, 0, 0, time.UTC)
	old := cutoff.Add(-48 * time.Hour)
	recent := cutoff.Add(48 * time.Hour)

	// Last session ended before cutoff: archived.
	staleTask := newTask("stale")
	setCreatedAt(staleTask, old)
	staleEnd := old.Add(time.Hour)
	addSession(staleTask, old, &staleEnd)

	// Old session plus a recent one: kept.
	activeTask := newTask("used-recently")
	setCreatedAt(activeTask, old)
	activeOldEnd := old.Add(time.Hour)
	addSession(activeTask, old, &activeOldEnd)
	activeRecentEnd := recent.Add(time.Hour)
	addSession(activeTask, recent, &activeRecentEnd)

	// Session started before cutoff and ended after it: kept.
	crossTask := newTask("crossing")
	setCreatedAt(crossTask, old)
	crossEnd := recent
	addSession(crossTask, old, &crossEnd)

	// Unfinished session started before cutoff: archived by started_at.
	unfinishedTask := newTask("unfinished-old")
	setCreatedAt(unfinishedTask, old)
	addSession(unfinishedTask, old, nil)

	// Unfinished session started after cutoff: kept.
	trackingTask := newTask("tracking-now")
	setCreatedAt(trackingTask, old)
	addSession(trackingTask, recent, nil)

	// Never used and created before cutoff: archived.
	neverUsedOld := newTask("never-used-old")
	setCreatedAt(neverUsedOld, old)

	// Never used and created after cutoff: kept.
	neverUsedNew := newTask("never-used-new")
	setCreatedAt(neverUsedNew, recent)

	archived, err := store.ArchiveUnusedTasks(ctx, cutoff)
	if err != nil {
		t.Fatalf("ArchiveUnusedTasks failed: %v", err)
	}
	if archived != 3 {
		t.Fatalf("unexpected archived count: got %d, want 3", archived)
	}

	tasks, err := store.ListRecentTasks(ctx)
	if err != nil {
		t.Fatalf("ListRecentTasks failed: %v", err)
	}
	got := make(map[string]bool, len(tasks))
	for _, task := range tasks {
		got[task.TaskName] = true
	}
	for _, name := range []string{"used-recently", "crossing", "tracking-now", "never-used-new"} {
		if !got[name] {
			t.Fatalf("task %q should remain listed: %+v", name, tasks)
		}
	}
	for _, name := range []string{"stale", "unfinished-old", "never-used-old"} {
		if got[name] {
			t.Fatalf("task %q should be archived: %+v", name, tasks)
		}
	}

	// Already archived tasks are not counted again.
	archived, err = store.ArchiveUnusedTasks(ctx, cutoff)
	if err != nil {
		t.Fatalf("ArchiveUnusedTasks second call failed: %v", err)
	}
	if archived != 0 {
		t.Fatalf("unexpected archived count on second call: got %d, want 0", archived)
	}
}

func TestGetOrCreateTaskUnarchivesArchivedTask(t *testing.T) {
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

	archived, err := store.ArchiveUnusedTasks(ctx, time.Now().Add(time.Hour))
	if err != nil {
		t.Fatalf("ArchiveUnusedTasks failed: %v", err)
	}
	if archived != 1 {
		t.Fatalf("unexpected archived count: got %d, want 1", archived)
	}

	restored, err := store.GetOrCreateTask(ctx, project.ID, "task-a")
	if err != nil {
		t.Fatalf("GetOrCreateTask after archive failed: %v", err)
	}
	if restored.ID != task.ID {
		t.Fatalf("expected same task ID: got %d, want %d", restored.ID, task.ID)
	}
	if restored.ArchivedAt != nil {
		t.Fatalf("expected task to be unarchived: %+v", restored)
	}

	tasks, err := store.ListRecentTasks(ctx)
	if err != nil {
		t.Fatalf("ListRecentTasks failed: %v", err)
	}
	if len(tasks) != 1 || tasks[0].TaskID != task.ID {
		t.Fatalf("restored task should be listed: %+v", tasks)
	}
}

func TestListArchivedTasksAndUnarchiveTask(t *testing.T) {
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
	used, err := store.GetOrCreateTask(ctx, project.ID, "used")
	if err != nil {
		t.Fatalf("GetOrCreateTask used failed: %v", err)
	}
	neverUsed, err := store.GetOrCreateTask(ctx, project.ID, "never-used")
	if err != nil {
		t.Fatalf("GetOrCreateTask never-used failed: %v", err)
	}
	kept, err := store.GetOrCreateTask(ctx, project.ID, "kept")
	if err != nil {
		t.Fatalf("GetOrCreateTask kept failed: %v", err)
	}

	usedStart := time.Unix(1_700_000_000, 0).UTC()
	session, err := store.StartSession(ctx, project.ID, used.ID, usedStart)
	if err != nil {
		t.Fatalf("StartSession failed: %v", err)
	}
	usedEnd := usedStart.Add(time.Hour)
	if err := store.EndSession(ctx, session.ID, usedEnd); err != nil {
		t.Fatalf("EndSession failed: %v", err)
	}

	setArchivedAt := func(taskID int64, archivedAt time.Time) {
		t.Helper()
		if _, err := store.db.ExecContext(ctx, `UPDATE tasks SET archived_at = ? WHERE id = ?`, archivedAt.Unix(), taskID); err != nil {
			t.Fatalf("update archived_at failed: %v", err)
		}
	}
	setArchivedAt(used.ID, time.Unix(1_710_000_000, 0))
	setArchivedAt(neverUsed.ID, time.Unix(1_720_000_000, 0))

	archived, err := store.ListArchivedTasks(ctx)
	if err != nil {
		t.Fatalf("ListArchivedTasks failed: %v", err)
	}
	if len(archived) != 2 {
		t.Fatalf("unexpected archived count: got %d, want 2: %+v", len(archived), archived)
	}
	if archived[0].TaskID != neverUsed.ID || archived[0].LastUsedAt != nil {
		t.Fatalf("expected most recently archived never-used task first: %+v", archived[0])
	}
	if archived[1].TaskID != used.ID || archived[1].LastUsedAt == nil || !archived[1].LastUsedAt.Equal(usedEnd) {
		t.Fatalf("unexpected second archived task: %+v", archived[1])
	}
	if archived[1].ProjectName != "alpha" || !archived[1].ArchivedAt.Equal(time.Unix(1_710_000_000, 0).UTC()) {
		t.Fatalf("unexpected archived task fields: %+v", archived[1])
	}

	if _, err := store.UnarchiveTask(ctx, used.ID); err != nil {
		t.Fatalf("UnarchiveTask failed: %v", err)
	}

	archived, err = store.ListArchivedTasks(ctx)
	if err != nil {
		t.Fatalf("ListArchivedTasks after unarchive failed: %v", err)
	}
	if len(archived) != 1 || archived[0].TaskID != neverUsed.ID {
		t.Fatalf("unexpected archived tasks after unarchive: %+v", archived)
	}

	recent, err := store.ListRecentTasks(ctx)
	if err != nil {
		t.Fatalf("ListRecentTasks failed: %v", err)
	}
	listed := map[int64]bool{}
	for _, task := range recent {
		listed[task.TaskID] = true
	}
	if !listed[used.ID] || !listed[kept.ID] || listed[neverUsed.ID] {
		t.Fatalf("unexpected recent tasks: %+v", recent)
	}

	if _, err := store.UnarchiveTask(ctx, 999999); err == nil {
		t.Fatal("expected error for missing task")
	}
}

func TestArchiveQueriesUseTaskIDIndex(t *testing.T) {
	t.Parallel()

	store := openTestStore(t)
	defer func() {
		_ = store.Close()
	}()

	ctx := context.Background()
	const indexQuery = `SELECT 1 FROM sqlite_master WHERE type='index' AND name = 'idx_sessions_task_id' LIMIT 1`
	var value int
	if err := store.db.QueryRowContext(ctx, indexQuery).Scan(&value); err != nil {
		t.Fatalf("idx_sessions_task_id not found: %v", err)
	}

	// Same correlated subquery as ArchiveUnusedTasks.
	const planQuery = `
EXPLAIN QUERY PLAN
SELECT 1 FROM tasks
WHERE archived_at IS NULL
	AND COALESCE(
		(
			SELECT MAX(COALESCE(s.ended_at, s.started_at))
			FROM sessions AS s
			WHERE s.task_id = tasks.id
		),
		tasks.created_at
	) < 0;
`
	rows, err := store.db.QueryContext(ctx, planQuery)
	if err != nil {
		t.Fatalf("explain query plan failed: %v", err)
	}
	defer rows.Close()

	var details []string
	for rows.Next() {
		var id, parent, notUsed int
		var detail string
		if err := rows.Scan(&id, &parent, &notUsed, &detail); err != nil {
			t.Fatalf("scan plan row: %v", err)
		}
		details = append(details, detail)
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("iterate plan rows: %v", err)
	}

	for _, detail := range details {
		if strings.Contains(detail, "idx_sessions_task_id") {
			return
		}
	}
	t.Fatalf("expected sessions lookup to use idx_sessions_task_id, plan: %v", details)
}

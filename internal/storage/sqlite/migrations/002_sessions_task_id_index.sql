-- ArchiveUnusedTasks and ListArchivedTasks look up sessions by task_id alone,
-- which idx_sessions_project_task (project_id, task_id) cannot serve.
CREATE INDEX IF NOT EXISTS idx_sessions_task_id ON sessions(task_id);

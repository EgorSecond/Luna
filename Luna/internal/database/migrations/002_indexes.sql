-- Migration 002: performance indexes

CREATE INDEX idx_tasks_team_id        ON tasks(team_id);
CREATE INDEX idx_tasks_assignee_id    ON tasks(assignee_id);
CREATE INDEX idx_tasks_status         ON tasks(status);
CREATE INDEX idx_tasks_created_at     ON tasks(created_at);

CREATE INDEX idx_task_history_task_id ON task_history(task_id);

CREATE INDEX idx_task_comments_task_id ON task_comments(task_id);

CREATE INDEX idx_team_members_user_id ON team_members(user_id);
CREATE INDEX idx_team_members_team_id ON team_members(team_id);

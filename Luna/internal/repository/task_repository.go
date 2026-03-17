package repository

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/egortujmukov/luna/internal/models"
)

// TaskRepository defines all DB operations for tasks, history, and comments.
type TaskRepository interface {
	Create(ctx context.Context, task *models.Task) (*models.Task, error)
	GetByID(ctx context.Context, id uint64) (*models.Task, error)
	GetResponseByID(ctx context.Context, id uint64) (*models.TaskResponse, error)
	Update(ctx context.Context, task *models.Task) error
	List(ctx context.Context, filter models.TaskFilter, page, pageSize int) ([]models.TaskResponse, int, error)

	GetHistory(ctx context.Context, taskID uint64) ([]models.TaskHistory, error)
	AddHistoryEntry(ctx context.Context, entry models.TaskHistory) error

	AddComment(ctx context.Context, comment models.TaskComment) (*models.TaskComment, error)
	GetComments(ctx context.Context, taskID uint64) ([]models.TaskComment, error)
}

type mysqlTaskRepository struct {
	db *sql.DB
}

func NewTaskRepository(db *sql.DB) TaskRepository {
	return &mysqlTaskRepository{db: db}
}

// ── Task CRUD ──────────────────────────────────────────────────────────────────

func (r *mysqlTaskRepository) Create(ctx context.Context, task *models.Task) (*models.Task, error) {
	now := time.Now().UTC()
	const query = `
		INSERT INTO tasks
			(title, description, status, priority, team_id, assignee_id, created_by, due_date, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`

	res, err := r.db.ExecContext(ctx, query,
		task.Title,
		nullableString(task.Description),
		task.Status,
		task.Priority,
		task.TeamID,
		nullableUint64(task.AssigneeID),
		task.CreatedBy,
		nullableDate(task.DueDate),
		now, now,
	)
	if err != nil {
		return nil, fmt.Errorf("create task: %w", err)
	}

	id, err := res.LastInsertId()
	if err != nil {
		return nil, fmt.Errorf("create task last id: %w", err)
	}

	task.ID = uint64(id)
	task.CreatedAt = now
	task.UpdatedAt = now
	return task, nil
}

func (r *mysqlTaskRepository) GetByID(ctx context.Context, id uint64) (*models.Task, error) {
	const query = `
		SELECT id, title, COALESCE(description,''), status, priority,
		       team_id, assignee_id, created_by, due_date, created_at, updated_at
		FROM tasks WHERE id = ?`

	task := &models.Task{}
	var assigneeID sql.NullInt64
	var dueDate sql.NullTime

	err := r.db.QueryRowContext(ctx, query, id).Scan(
		&task.ID, &task.Title, &task.Description, &task.Status, &task.Priority,
		&task.TeamID, &assigneeID, &task.CreatedBy, &dueDate,
		&task.CreatedAt, &task.UpdatedAt,
	)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, fmt.Errorf("get task by id: %w", ErrNotFound)
		}
		return nil, fmt.Errorf("get task by id: %w", err)
	}

	if assigneeID.Valid {
		v := uint64(assigneeID.Int64)
		task.AssigneeID = &v
	}
	if dueDate.Valid {
		task.DueDate = &dueDate.Time
	}
	return task, nil
}

// GetResponseByID runs a single JOIN query and returns the enriched TaskResponse.
func (r *mysqlTaskRepository) GetResponseByID(ctx context.Context, id uint64) (*models.TaskResponse, error) {
	const query = `
		SELECT t.id, t.title, COALESCE(t.description,''), t.status, t.priority,
		       t.team_id, t.assignee_id, t.created_by, t.due_date,
		       t.created_at, t.updated_at,
		       COALESCE(u1.username,'') AS assignee_name,
		       u2.username              AS creator_name
		FROM tasks t
		LEFT JOIN users u1 ON t.assignee_id = u1.id
		JOIN  users u2 ON t.created_by   = u2.id
		WHERE t.id = ?`

	tr, err := scanTaskResponse(r.db.QueryRowContext(ctx, query, id))
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, fmt.Errorf("get task response by id: %w", ErrNotFound)
		}
		return nil, fmt.Errorf("get task response by id: %w", err)
	}
	return tr, nil
}

func (r *mysqlTaskRepository) Update(ctx context.Context, task *models.Task) error {
	const query = `
		UPDATE tasks
		SET title = ?, description = ?, status = ?, priority = ?,
		    assignee_id = ?, due_date = ?, updated_at = ?
		WHERE id = ?`

	_, err := r.db.ExecContext(ctx, query,
		task.Title,
		nullableString(task.Description),
		task.Status,
		task.Priority,
		nullableUint64(task.AssigneeID),
		nullableDate(task.DueDate),
		task.UpdatedAt,
		task.ID,
	)
	if err != nil {
		return fmt.Errorf("update task: %w", err)
	}
	return nil
}

// List runs a dynamic WHERE-clause query with LIMIT/OFFSET pagination.
// It fires two queries: COUNT(*) for total and SELECT … LIMIT ? OFFSET ? for data.
func (r *mysqlTaskRepository) List(
	ctx context.Context,
	filter models.TaskFilter,
	page, pageSize int,
) ([]models.TaskResponse, int, error) {
	// ── Build dynamic WHERE ───────────────────────────────────────────────────
	where := "WHERE t.team_id = ?"
	filterArgs := []interface{}{filter.TeamID}

	if filter.Status != "" {
		where += " AND t.status = ?"
		filterArgs = append(filterArgs, filter.Status)
	}
	if filter.AssigneeID != nil {
		where += " AND t.assignee_id = ?"
		filterArgs = append(filterArgs, *filter.AssigneeID)
	}
	if filter.Priority != "" {
		where += " AND t.priority = ?"
		filterArgs = append(filterArgs, filter.Priority)
	}

	// ── COUNT ─────────────────────────────────────────────────────────────────
	countQuery := "SELECT COUNT(*) FROM tasks t " + where
	var total int
	if err := r.db.QueryRowContext(ctx, countQuery, filterArgs...).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("list tasks count: %w", err)
	}
	if total == 0 {
		return []models.TaskResponse{}, 0, nil
	}

	// ── DATA ──────────────────────────────────────────────────────────────────
	dataQuery := `
		SELECT t.id, t.title, COALESCE(t.description,''), t.status, t.priority,
		       t.team_id, t.assignee_id, t.created_by, t.due_date,
		       t.created_at, t.updated_at,
		       COALESCE(u1.username,'') AS assignee_name,
		       u2.username              AS creator_name
		FROM tasks t
		LEFT JOIN users u1 ON t.assignee_id = u1.id
		JOIN  users u2 ON t.created_by   = u2.id
		` + where + `
		ORDER BY t.created_at DESC
		LIMIT ? OFFSET ?`

	offset := (page - 1) * pageSize
	// Build a fresh slice so appending doesn't mutate filterArgs' backing array.
	dataArgs := make([]interface{}, len(filterArgs), len(filterArgs)+2)
	copy(dataArgs, filterArgs)
	dataArgs = append(dataArgs, pageSize, offset)

	rows, err := r.db.QueryContext(ctx, dataQuery, dataArgs...)
	if err != nil {
		return nil, 0, fmt.Errorf("list tasks query: %w", err)
	}
	defer rows.Close()

	var results []models.TaskResponse
	for rows.Next() {
		tr, err := scanTaskResponseRow(rows)
		if err != nil {
			return nil, 0, fmt.Errorf("list tasks scan: %w", err)
		}
		results = append(results, *tr)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, fmt.Errorf("list tasks rows: %w", err)
	}
	return results, total, nil
}

// ── History ───────────────────────────────────────────────────────────────────

func (r *mysqlTaskRepository) GetHistory(ctx context.Context, taskID uint64) ([]models.TaskHistory, error) {
	const query = `
		SELECT th.id, th.task_id, th.changed_by,
		       COALESCE(th.old_value,''), COALESCE(th.new_value,''),
		       th.field_name, th.changed_at,
		       u.username
		FROM task_history th
		JOIN users u ON th.changed_by = u.id
		WHERE th.task_id = ?
		ORDER BY th.changed_at ASC`

	rows, err := r.db.QueryContext(ctx, query, taskID)
	if err != nil {
		return nil, fmt.Errorf("get history query: %w", err)
	}
	defer rows.Close()

	var history []models.TaskHistory
	for rows.Next() {
		var h models.TaskHistory
		if err := rows.Scan(
			&h.ID, &h.TaskID, &h.ChangedBy,
			&h.OldValue, &h.NewValue,
			&h.FieldName, &h.ChangedAt,
			&h.ChangedByUsername,
		); err != nil {
			return nil, fmt.Errorf("get history scan: %w", err)
		}
		history = append(history, h)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("get history rows: %w", err)
	}
	return history, nil
}

func (r *mysqlTaskRepository) AddHistoryEntry(ctx context.Context, entry models.TaskHistory) error {
	const query = `
		INSERT INTO task_history (task_id, changed_by, field_name, old_value, new_value, changed_at)
		VALUES (?, ?, ?, ?, ?, ?)`

	_, err := r.db.ExecContext(ctx, query,
		entry.TaskID, entry.ChangedBy, entry.FieldName,
		nullableString(entry.OldValue), nullableString(entry.NewValue),
		time.Now().UTC(),
	)
	if err != nil {
		return fmt.Errorf("add history entry: %w", err)
	}
	return nil
}

// ── Comments ──────────────────────────────────────────────────────────────────

func (r *mysqlTaskRepository) AddComment(ctx context.Context, comment models.TaskComment) (*models.TaskComment, error) {
	now := time.Now().UTC()
	const insertSQL = `
		INSERT INTO task_comments (task_id, user_id, content, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?)`

	res, err := r.db.ExecContext(ctx, insertSQL, comment.TaskID, comment.UserID, comment.Content, now, now)
	if err != nil {
		return nil, fmt.Errorf("add comment insert: %w", err)
	}

	id, err := res.LastInsertId()
	if err != nil {
		return nil, fmt.Errorf("add comment last id: %w", err)
	}

	// Fetch back with username via JOIN.
	const selectSQL = `
		SELECT tc.id, tc.task_id, tc.user_id, tc.content, tc.created_at, tc.updated_at,
		       u.username
		FROM task_comments tc
		JOIN users u ON tc.user_id = u.id
		WHERE tc.id = ?`

	var c models.TaskComment
	err = r.db.QueryRowContext(ctx, selectSQL, id).Scan(
		&c.ID, &c.TaskID, &c.UserID, &c.Content, &c.CreatedAt, &c.UpdatedAt,
		&c.Username,
	)
	if err != nil {
		return nil, fmt.Errorf("add comment fetch: %w", err)
	}
	return &c, nil
}

func (r *mysqlTaskRepository) GetComments(ctx context.Context, taskID uint64) ([]models.TaskComment, error) {
	const query = `
		SELECT tc.id, tc.task_id, tc.user_id, tc.content, tc.created_at, tc.updated_at,
		       u.username
		FROM task_comments tc
		JOIN users u ON tc.user_id = u.id
		WHERE tc.task_id = ?
		ORDER BY tc.created_at ASC`

	rows, err := r.db.QueryContext(ctx, query, taskID)
	if err != nil {
		return nil, fmt.Errorf("get comments query: %w", err)
	}
	defer rows.Close()

	var comments []models.TaskComment
	for rows.Next() {
		var c models.TaskComment
		if err := rows.Scan(
			&c.ID, &c.TaskID, &c.UserID, &c.Content, &c.CreatedAt, &c.UpdatedAt,
			&c.Username,
		); err != nil {
			return nil, fmt.Errorf("get comments scan: %w", err)
		}
		comments = append(comments, c)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("get comments rows: %w", err)
	}
	return comments, nil
}

// ── scan helpers ──────────────────────────────────────────────────────────────

// scanTaskResponse scans from a *sql.Row (single-row query).
func scanTaskResponse(row *sql.Row) (*models.TaskResponse, error) {
	var tr models.TaskResponse
	var assigneeID sql.NullInt64
	var dueDate sql.NullTime

	err := row.Scan(
		&tr.ID, &tr.Title, &tr.Description, &tr.Status, &tr.Priority,
		&tr.TeamID, &assigneeID, &tr.CreatedBy, &dueDate,
		&tr.CreatedAt, &tr.UpdatedAt,
		&tr.AssigneeName, &tr.CreatorName,
	)
	if err != nil {
		return nil, err
	}

	applyNullableFields(&tr, assigneeID, dueDate)
	return &tr, nil
}

// scanTaskResponseRow scans from a *sql.Rows (multi-row query).
func scanTaskResponseRow(rows *sql.Rows) (*models.TaskResponse, error) {
	var tr models.TaskResponse
	var assigneeID sql.NullInt64
	var dueDate sql.NullTime

	if err := rows.Scan(
		&tr.ID, &tr.Title, &tr.Description, &tr.Status, &tr.Priority,
		&tr.TeamID, &assigneeID, &tr.CreatedBy, &dueDate,
		&tr.CreatedAt, &tr.UpdatedAt,
		&tr.AssigneeName, &tr.CreatorName,
	); err != nil {
		return nil, err
	}

	applyNullableFields(&tr, assigneeID, dueDate)
	return &tr, nil
}

func applyNullableFields(tr *models.TaskResponse, aid sql.NullInt64, dd sql.NullTime) {
	if aid.Valid {
		v := uint64(aid.Int64)
		tr.AssigneeID = &v
	}
	if dd.Valid {
		s := dd.Time.Format("2006-01-02")
		tr.DueDate = &s
	}
}

// ── SQL null helpers (package-level, usable from other repo files) ─────────────

func nullableUint64(v *uint64) interface{} {
	if v == nil {
		return nil
	}
	return *v
}

func nullableDate(t *time.Time) interface{} {
	if t == nil {
		return nil
	}
	return t.Format("2006-01-02")
}

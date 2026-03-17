package models

import "time"

// ── DB row models ──────────────────────────────────────────────────────────────

type Task struct {
	ID          uint64
	Title       string
	Description string
	Status      string    // todo | in_progress | done | cancelled
	Priority    string    // low | medium | high
	TeamID      uint64
	AssigneeID  *uint64   // nullable
	CreatedBy   uint64
	DueDate     *time.Time // nullable DATE column
	CreatedAt   time.Time
	UpdatedAt   time.Time
}

type TaskHistory struct {
	ID                uint64    `json:"id"`
	TaskID            uint64    `json:"task_id"`
	ChangedBy         uint64    `json:"changed_by"`
	ChangedByUsername string    `json:"changed_by_username"` // populated via JOIN
	FieldName         string    `json:"field_name"`
	OldValue          string    `json:"old_value"`
	NewValue          string    `json:"new_value"`
	ChangedAt         time.Time `json:"changed_at"`
}

type TaskComment struct {
	ID        uint64    `json:"id"`
	TaskID    uint64    `json:"task_id"`
	UserID    uint64    `json:"user_id"`
	Username  string    `json:"username"` // populated via JOIN
	Content   string    `json:"content"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

// ── Request payloads ──────────────────────────────────────────────────────────

type CreateTaskRequest struct {
	Title       string  `json:"title"        binding:"required,min=1,max=255"`
	Description string  `json:"description"`
	// Status defaults to "todo" if omitted
	Status      string  `json:"status"       binding:"omitempty,oneof=todo in_progress done cancelled"`
	// Priority defaults to "medium" if omitted
	Priority    string  `json:"priority"     binding:"omitempty,oneof=low medium high"`
	TeamID      uint64  `json:"team_id"      binding:"required"`
	AssigneeID  *uint64 `json:"assignee_id"`
	// DueDate is "YYYY-MM-DD" or omitted
	DueDate     *string `json:"due_date"     binding:"omitempty"`
}

// UpdateTaskRequest uses pointer fields: nil = "not provided / keep as-is".
// AssigneeID = 0 clears the assignee. DueDate = "" clears the due date.
type UpdateTaskRequest struct {
	Title       *string `json:"title"        binding:"omitempty,min=1,max=255"`
	Description *string `json:"description"`
	Status      *string `json:"status"       binding:"omitempty,oneof=todo in_progress done cancelled"`
	Priority    *string `json:"priority"     binding:"omitempty,oneof=low medium high"`
	AssigneeID  *uint64 `json:"assignee_id"`
	DueDate     *string `json:"due_date"     binding:"omitempty"`
}

// AddCommentRequest is the body for POST /tasks/:id/comments.
type AddCommentRequest struct {
	Content string `json:"content" binding:"required,min=1,max=5000"`
}

// ── Query / filter ────────────────────────────────────────────────────────────

// TaskFilter is bound from URL query params via ShouldBindQuery.
type TaskFilter struct {
	TeamID     uint64  `form:"team_id"      binding:"required"`
	Status     string  `form:"status"       binding:"omitempty,oneof=todo in_progress done cancelled"`
	AssigneeID *uint64 `form:"assignee_id"`
	Priority   string  `form:"priority"     binding:"omitempty,oneof=low medium high"`
}

// ── Response payloads ─────────────────────────────────────────────────────────

// TaskResponse is the enriched task returned by API endpoints.
// AssigneeName and CreatorName are populated via JOIN with users.
type TaskResponse struct {
	ID           uint64    `json:"id"`
	Title        string    `json:"title"`
	Description  string    `json:"description"`
	Status       string    `json:"status"`
	Priority     string    `json:"priority"`
	TeamID       uint64    `json:"team_id"`
	AssigneeID   *uint64   `json:"assignee_id"`
	AssigneeName string    `json:"assignee_name"` // empty string when no assignee
	CreatedBy    uint64    `json:"created_by"`
	CreatorName  string    `json:"creator_name"`
	DueDate      *string   `json:"due_date"`  // "YYYY-MM-DD" or null
	CreatedAt    time.Time `json:"created_at"`
	UpdatedAt    time.Time `json:"updated_at"`
}

// TaskListResponse wraps a paginated list of tasks.
type TaskListResponse struct {
	Items      []TaskResponse `json:"items"`
	Total      int            `json:"total"`
	Page       int            `json:"page"`
	PageSize   int            `json:"page_size"`
	TotalPages int            `json:"total_pages"`
}

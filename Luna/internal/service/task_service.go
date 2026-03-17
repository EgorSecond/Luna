package service

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strconv"
	"time"

	"github.com/egortujmukov/luna/internal/cache"
	"github.com/egortujmukov/luna/internal/models"
	"github.com/egortujmukov/luna/internal/repository"
)

// Sentinel errors for task operations.
var (
	ErrTaskNotFound    = errors.New("task not found")
	ErrTaskAccessDenied = errors.New("access denied: not a team member")
)

// TaskService defines business logic for tasks, history, and comments.
type TaskService interface {
	CreateTask(ctx context.Context, userID uint64, req models.CreateTaskRequest) (*models.TaskResponse, error)
	GetTask(ctx context.Context, userID, taskID uint64) (*models.TaskResponse, error)
	UpdateTask(ctx context.Context, userID, taskID uint64, req models.UpdateTaskRequest) (*models.TaskResponse, error)
	ListTasks(ctx context.Context, userID uint64, filter models.TaskFilter, page, pageSize int) (*models.TaskListResponse, error)
	GetTaskHistory(ctx context.Context, userID, taskID uint64) ([]models.TaskHistory, error)
	AddComment(ctx context.Context, userID, taskID uint64, content string) (*models.TaskComment, error)
	GetComments(ctx context.Context, userID, taskID uint64) ([]models.TaskComment, error)
}

type taskService struct {
	taskRepo  repository.TaskRepository
	teamRepo  repository.TeamRepository
	taskCache cache.TaskCacher
}

func NewTaskService(
	taskRepo repository.TaskRepository,
	teamRepo repository.TeamRepository,
	taskCache cache.TaskCacher,
) TaskService {
	return &taskService{
		taskRepo:  taskRepo,
		teamRepo:  teamRepo,
		taskCache: taskCache,
	}
}

// ── CreateTask ────────────────────────────────────────────────────────────────

func (s *taskService) CreateTask(
	ctx context.Context,
	userID uint64,
	req models.CreateTaskRequest,
) (*models.TaskResponse, error) {
	ok, err := s.teamRepo.IsMember(ctx, req.TeamID, userID)
	if err != nil {
		return nil, fmt.Errorf("create task check member: %w", err)
	}
	if !ok {
		return nil, fmt.Errorf("create task: %w", ErrTaskAccessDenied)
	}

	task := &models.Task{
		Title:       req.Title,
		Description: req.Description,
		Status:      req.Status,
		Priority:    req.Priority,
		TeamID:      req.TeamID,
		AssigneeID:  req.AssigneeID,
		CreatedBy:   userID,
	}
	if task.Status == "" {
		task.Status = "todo"
	}
	if task.Priority == "" {
		task.Priority = "medium"
	}
	if req.DueDate != nil && *req.DueDate != "" {
		t, err := time.Parse("2006-01-02", *req.DueDate)
		if err != nil {
			return nil, fmt.Errorf("create task invalid due_date: %w", err)
		}
		task.DueDate = &t
	}

	task, err = s.taskRepo.Create(ctx, task)
	if err != nil {
		return nil, fmt.Errorf("create task: %w", err)
	}

	// Invalidate the team's task-list cache pages (best-effort).
	if err := s.taskCache.InvalidateTeamTasks(ctx, req.TeamID); err != nil {
		slog.Warn("create task: invalidate cache", "teamID", req.TeamID, "err", err)
	}

	return s.taskRepo.GetResponseByID(ctx, task.ID)
}

// ── GetTask ───────────────────────────────────────────────────────────────────

func (s *taskService) GetTask(ctx context.Context, userID, taskID uint64) (*models.TaskResponse, error) {
	tr, err := s.taskRepo.GetResponseByID(ctx, taskID)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			return nil, fmt.Errorf("get task: %w", ErrTaskNotFound)
		}
		return nil, fmt.Errorf("get task: %w", err)
	}

	ok, err := s.teamRepo.IsMember(ctx, tr.TeamID, userID)
	if err != nil {
		return nil, fmt.Errorf("get task check member: %w", err)
	}
	if !ok {
		return nil, fmt.Errorf("get task: %w", ErrTaskAccessDenied)
	}
	return tr, nil
}

// ── UpdateTask ────────────────────────────────────────────────────────────────

func (s *taskService) UpdateTask(
	ctx context.Context,
	userID, taskID uint64,
	req models.UpdateTaskRequest,
) (*models.TaskResponse, error) {
	// Load current state.
	task, err := s.taskRepo.GetByID(ctx, taskID)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			return nil, fmt.Errorf("update task: %w", ErrTaskNotFound)
		}
		return nil, fmt.Errorf("update task get: %w", err)
	}

	ok, err := s.teamRepo.IsMember(ctx, task.TeamID, userID)
	if err != nil {
		return nil, fmt.Errorf("update task check member: %w", err)
	}
	if !ok {
		return nil, fmt.Errorf("update task: %w", ErrTaskAccessDenied)
	}

	// Diff fields and accumulate history entries.
	var entries []models.TaskHistory

	addEntry := func(field, oldVal, newVal string) {
		if oldVal != newVal {
			entries = append(entries, models.TaskHistory{
				TaskID:    taskID,
				ChangedBy: userID,
				FieldName: field,
				OldValue:  oldVal,
				NewValue:  newVal,
			})
		}
	}

	if req.Title != nil {
		addEntry("title", task.Title, *req.Title)
		task.Title = *req.Title
	}
	if req.Description != nil {
		addEntry("description", task.Description, *req.Description)
		task.Description = *req.Description
	}
	if req.Status != nil {
		addEntry("status", task.Status, *req.Status)
		task.Status = *req.Status
	}
	if req.Priority != nil {
		addEntry("priority", task.Priority, *req.Priority)
		task.Priority = *req.Priority
	}
	if req.AssigneeID != nil {
		oldStr := ""
		if task.AssigneeID != nil {
			oldStr = strconv.FormatUint(*task.AssigneeID, 10)
		}
		newStr := ""
		if *req.AssigneeID != 0 {
			newStr = strconv.FormatUint(*req.AssigneeID, 10)
			v := *req.AssigneeID
			task.AssigneeID = &v
		} else {
			task.AssigneeID = nil
		}
		addEntry("assignee_id", oldStr, newStr)
	}
	if req.DueDate != nil {
		oldStr := ""
		if task.DueDate != nil {
			oldStr = task.DueDate.Format("2006-01-02")
		}
		newStr := *req.DueDate
		addEntry("due_date", oldStr, newStr)

		if newStr == "" {
			task.DueDate = nil
		} else {
			parsed, err := time.Parse("2006-01-02", newStr)
			if err != nil {
				return nil, fmt.Errorf("update task invalid due_date: %w", err)
			}
			task.DueDate = &parsed
		}
	}

	task.UpdatedAt = time.Now().UTC()

	if err := s.taskRepo.Update(ctx, task); err != nil {
		return nil, fmt.Errorf("update task save: %w", err)
	}

	// Persist history entries (non-fatal on individual failures).
	for _, entry := range entries {
		if err := s.taskRepo.AddHistoryEntry(ctx, entry); err != nil {
			slog.Error("update task add history entry",
				"taskID", taskID, "field", entry.FieldName, "err", err)
		}
	}

	// Invalidate Redis cache (non-fatal).
	if err := s.taskCache.InvalidateTeamTasks(ctx, task.TeamID); err != nil {
		slog.Warn("update task invalidate cache", "teamID", task.TeamID, "err", err)
	}

	return s.taskRepo.GetResponseByID(ctx, taskID)
}

// ── ListTasks ─────────────────────────────────────────────────────────────────

func (s *taskService) ListTasks(
	ctx context.Context,
	userID uint64,
	filter models.TaskFilter,
	page, pageSize int,
) (*models.TaskListResponse, error) {
	ok, err := s.teamRepo.IsMember(ctx, filter.TeamID, userID)
	if err != nil {
		return nil, fmt.Errorf("list tasks check member: %w", err)
	}
	if !ok {
		return nil, fmt.Errorf("list tasks: %w", ErrTaskAccessDenied)
	}

	// Only cache simple "all tasks for a team" requests (no extra filters).
	// Requests with status/assignee/priority filters are too varied to cache efficiently.
	useCache := !hasExtraFilters(filter)
	var cacheKey string

	if useCache {
		cacheKey = buildCacheKey(filter.TeamID, page, pageSize)
		var cached models.TaskListResponse
		found, err := s.taskCache.GetTaskList(ctx, cacheKey, &cached)
		if err != nil {
			slog.Warn("list tasks cache get", "key", cacheKey, "err", err)
		} else if found {
			return &cached, nil
		}
	}

	items, total, err := s.taskRepo.List(ctx, filter, page, pageSize)
	if err != nil {
		return nil, fmt.Errorf("list tasks query: %w", err)
	}

	totalPages := (total + pageSize - 1) / pageSize
	if totalPages == 0 {
		totalPages = 1
	}

	resp := &models.TaskListResponse{
		Items:      items,
		Total:      total,
		Page:       page,
		PageSize:   pageSize,
		TotalPages: totalPages,
	}

	if useCache {
		if err := s.taskCache.SetTaskList(ctx, cacheKey, resp, 5*time.Minute); err != nil {
			slog.Warn("list tasks cache set", "key", cacheKey, "err", err)
		}
	}

	return resp, nil
}

// ── GetTaskHistory ────────────────────────────────────────────────────────────

func (s *taskService) GetTaskHistory(ctx context.Context, userID, taskID uint64) ([]models.TaskHistory, error) {
	task, err := s.taskRepo.GetByID(ctx, taskID)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			return nil, fmt.Errorf("get task history: %w", ErrTaskNotFound)
		}
		return nil, fmt.Errorf("get task history get task: %w", err)
	}

	ok, err := s.teamRepo.IsMember(ctx, task.TeamID, userID)
	if err != nil {
		return nil, fmt.Errorf("get task history check member: %w", err)
	}
	if !ok {
		return nil, fmt.Errorf("get task history: %w", ErrTaskAccessDenied)
	}

	history, err := s.taskRepo.GetHistory(ctx, taskID)
	if err != nil {
		return nil, fmt.Errorf("get task history: %w", err)
	}
	return history, nil
}

// ── AddComment ────────────────────────────────────────────────────────────────

func (s *taskService) AddComment(ctx context.Context, userID, taskID uint64, content string) (*models.TaskComment, error) {
	task, err := s.taskRepo.GetByID(ctx, taskID)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			return nil, fmt.Errorf("add comment: %w", ErrTaskNotFound)
		}
		return nil, fmt.Errorf("add comment get task: %w", err)
	}

	ok, err := s.teamRepo.IsMember(ctx, task.TeamID, userID)
	if err != nil {
		return nil, fmt.Errorf("add comment check member: %w", err)
	}
	if !ok {
		return nil, fmt.Errorf("add comment: %w", ErrTaskAccessDenied)
	}

	comment, err := s.taskRepo.AddComment(ctx, models.TaskComment{
		TaskID:  taskID,
		UserID:  userID,
		Content: content,
	})
	if err != nil {
		return nil, fmt.Errorf("add comment: %w", err)
	}
	return comment, nil
}

// ── GetComments ───────────────────────────────────────────────────────────────

func (s *taskService) GetComments(ctx context.Context, userID, taskID uint64) ([]models.TaskComment, error) {
	task, err := s.taskRepo.GetByID(ctx, taskID)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			return nil, fmt.Errorf("get comments: %w", ErrTaskNotFound)
		}
		return nil, fmt.Errorf("get comments get task: %w", err)
	}

	ok, err := s.teamRepo.IsMember(ctx, task.TeamID, userID)
	if err != nil {
		return nil, fmt.Errorf("get comments check member: %w", err)
	}
	if !ok {
		return nil, fmt.Errorf("get comments: %w", ErrTaskAccessDenied)
	}

	comments, err := s.taskRepo.GetComments(ctx, taskID)
	if err != nil {
		return nil, fmt.Errorf("get comments: %w", err)
	}
	return comments, nil
}

// ── cache key helpers ─────────────────────────────────────────────────────────

// hasExtraFilters reports whether filter contains any constraint beyond team_id.
func hasExtraFilters(f models.TaskFilter) bool {
	return f.Status != "" || f.AssigneeID != nil || f.Priority != ""
}

// buildCacheKey returns the Redis key for a plain (no-filter) paginated task list.
// Pattern: tasks:team:<id>:page:<n>:size:<n>
// The InvalidateTeamTasks method deletes all keys matching tasks:team:<id>:*.
func buildCacheKey(teamID uint64, page, pageSize int) string {
	return fmt.Sprintf("tasks:team:%d:page:%d:size:%d", teamID, page, pageSize)
}

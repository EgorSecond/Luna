package handler

import (
	"errors"
	"log/slog"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"

	"github.com/egortujmukov/luna/internal/middleware"
	"github.com/egortujmukov/luna/internal/models"
	"github.com/egortujmukov/luna/internal/service"
)

// TaskHandler handles all /api/v1/tasks endpoints.
type TaskHandler struct {
	taskSvc service.TaskService
}

func NewTaskHandler(taskSvc service.TaskService) *TaskHandler {
	return &TaskHandler{taskSvc: taskSvc}
}

// CreateTask godoc
//
//	POST /api/v1/tasks
//	Auth required.
//	201 → TaskResponse | 400 | 403 | 500
func (h *TaskHandler) CreateTask(c *gin.Context) {
	userID, ok := middleware.GetUserID(c)
	if !ok {
		Error(c, http.StatusUnauthorized, "unauthorized")
		return
	}

	var req models.CreateTaskRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		Error(c, http.StatusBadRequest, err.Error())
		return
	}

	task, err := h.taskSvc.CreateTask(c.Request.Context(), userID, req)
	if err != nil {
		h.handleTaskError(c, "create task", err)
		return
	}

	Success(c, http.StatusCreated, task)
}

// ListTasks godoc
//
//	GET /api/v1/tasks?team_id=1&status=todo&assignee_id=5&priority=high&page=1&page_size=20
//	Auth required.
//	200 → TaskListResponse | 400 | 403 | 500
func (h *TaskHandler) ListTasks(c *gin.Context) {
	userID, ok := middleware.GetUserID(c)
	if !ok {
		Error(c, http.StatusUnauthorized, "unauthorized")
		return
	}

	var filter models.TaskFilter
	if err := c.ShouldBindQuery(&filter); err != nil {
		Error(c, http.StatusBadRequest, err.Error())
		return
	}

	page := queryInt(c, "page", 1, 1, 10_000)
	pageSize := queryInt(c, "page_size", 20, 1, 100)

	result, err := h.taskSvc.ListTasks(c.Request.Context(), userID, filter, page, pageSize)
	if err != nil {
		h.handleTaskError(c, "list tasks", err)
		return
	}

	Success(c, http.StatusOK, result)
}

// GetTask godoc
//
//	GET /api/v1/tasks/:id
//	Auth required.
//	200 → TaskResponse | 400 | 403 | 404 | 500
func (h *TaskHandler) GetTask(c *gin.Context) {
	taskID, err := parseUint64Param(c, "id")
	if err != nil {
		Error(c, http.StatusBadRequest, "invalid task id")
		return
	}

	userID, ok := middleware.GetUserID(c)
	if !ok {
		Error(c, http.StatusUnauthorized, "unauthorized")
		return
	}

	task, err := h.taskSvc.GetTask(c.Request.Context(), userID, taskID)
	if err != nil {
		h.handleTaskError(c, "get task", err)
		return
	}

	Success(c, http.StatusOK, task)
}

// UpdateTask godoc
//
//	PUT /api/v1/tasks/:id
//	Auth required. Only changed fields are written; unchanged fields keep their values.
//	200 → TaskResponse | 400 | 403 | 404 | 500
func (h *TaskHandler) UpdateTask(c *gin.Context) {
	taskID, err := parseUint64Param(c, "id")
	if err != nil {
		Error(c, http.StatusBadRequest, "invalid task id")
		return
	}

	userID, ok := middleware.GetUserID(c)
	if !ok {
		Error(c, http.StatusUnauthorized, "unauthorized")
		return
	}

	var req models.UpdateTaskRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		Error(c, http.StatusBadRequest, err.Error())
		return
	}

	task, err := h.taskSvc.UpdateTask(c.Request.Context(), userID, taskID, req)
	if err != nil {
		h.handleTaskError(c, "update task", err)
		return
	}

	Success(c, http.StatusOK, task)
}

// GetTaskHistory godoc
//
//	GET /api/v1/tasks/:id/history
//	Auth required.
//	200 → []TaskHistory | 400 | 403 | 404 | 500
func (h *TaskHandler) GetTaskHistory(c *gin.Context) {
	taskID, err := parseUint64Param(c, "id")
	if err != nil {
		Error(c, http.StatusBadRequest, "invalid task id")
		return
	}

	userID, ok := middleware.GetUserID(c)
	if !ok {
		Error(c, http.StatusUnauthorized, "unauthorized")
		return
	}

	history, err := h.taskSvc.GetTaskHistory(c.Request.Context(), userID, taskID)
	if err != nil {
		h.handleTaskError(c, "get task history", err)
		return
	}

	Success(c, http.StatusOK, history)
}

// AddComment godoc
//
//	POST /api/v1/tasks/:id/comments
//	Auth required.
//	201 → TaskComment | 400 | 403 | 404 | 500
func (h *TaskHandler) AddComment(c *gin.Context) {
	taskID, err := parseUint64Param(c, "id")
	if err != nil {
		Error(c, http.StatusBadRequest, "invalid task id")
		return
	}

	userID, ok := middleware.GetUserID(c)
	if !ok {
		Error(c, http.StatusUnauthorized, "unauthorized")
		return
	}

	var req models.AddCommentRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		Error(c, http.StatusBadRequest, err.Error())
		return
	}

	comment, err := h.taskSvc.AddComment(c.Request.Context(), userID, taskID, req.Content)
	if err != nil {
		h.handleTaskError(c, "add comment", err)
		return
	}

	Success(c, http.StatusCreated, comment)
}

// GetComments godoc
//
//	GET /api/v1/tasks/:id/comments
//	Auth required.
//	200 → []TaskComment | 400 | 403 | 404 | 500
func (h *TaskHandler) GetComments(c *gin.Context) {
	taskID, err := parseUint64Param(c, "id")
	if err != nil {
		Error(c, http.StatusBadRequest, "invalid task id")
		return
	}

	userID, ok := middleware.GetUserID(c)
	if !ok {
		Error(c, http.StatusUnauthorized, "unauthorized")
		return
	}

	comments, err := h.taskSvc.GetComments(c.Request.Context(), userID, taskID)
	if err != nil {
		h.handleTaskError(c, "get comments", err)
		return
	}

	Success(c, http.StatusOK, comments)
}

// ── shared error mapping ──────────────────────────────────────────────────────

func (h *TaskHandler) handleTaskError(c *gin.Context, op string, err error) {
	switch {
	case errors.Is(err, service.ErrTaskNotFound):
		Error(c, http.StatusNotFound, "task not found")
	case errors.Is(err, service.ErrTaskAccessDenied):
		Error(c, http.StatusForbidden, "you are not a member of this team")
	default:
		slog.Error(op, "err", err)
		Error(c, http.StatusInternalServerError, op+" failed")
	}
}

// ── query param helpers ───────────────────────────────────────────────────────

// queryInt reads a named query parameter as int, applying min/max clamps and
// returning defaultVal when the parameter is absent or unparseable.
func queryInt(c *gin.Context, name string, defaultVal, min, max int) int {
	raw := c.Query(name)
	if raw == "" {
		return defaultVal
	}
	v, err := strconv.Atoi(raw)
	if err != nil || v < min {
		return min
	}
	if v > max {
		return max
	}
	return v
}

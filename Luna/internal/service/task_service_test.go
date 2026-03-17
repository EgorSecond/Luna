package service_test

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	testmocks "github.com/egortujmukov/luna/internal/mocks"
	"github.com/egortujmukov/luna/internal/models"
	"github.com/egortujmukov/luna/internal/repository"
	"github.com/egortujmukov/luna/internal/service"
)

func newTaskSvc(
	taskRepo *testmocks.MockTaskRepository,
	teamRepo *testmocks.MockTeamRepository,
	taskCache *testmocks.MockTaskCacher,
) service.TaskService {
	return service.NewTaskService(taskRepo, teamRepo, taskCache)
}

// ── CreateTask ────────────────────────────────────────────────────────────────

func TestCreateTask_Success(t *testing.T) {
	taskRepo := new(testmocks.MockTaskRepository)
	teamRepo := new(testmocks.MockTeamRepository)
	taskCache := new(testmocks.MockTaskCacher)
	svc := newTaskSvc(taskRepo, teamRepo, taskCache)

	ctx := context.Background()
	userID := uint64(1)
	req := models.CreateTaskRequest{
		Title:    "Fix bug",
		Status:   "todo",
		Priority: "high",
		TeamID:   10,
	}

	createdTask := &models.Task{ID: 99, Title: "Fix bug", TeamID: 10, CreatedBy: userID}
	taskResp := &models.TaskResponse{ID: 99, Title: "Fix bug", TeamID: 10}

	teamRepo.On("IsMember", ctx, uint64(10), userID).Return(true, nil)
	taskRepo.On("Create", ctx, mock.AnythingOfType("*models.Task")).Return(createdTask, nil)
	taskCache.On("InvalidateTeamTasks", ctx, uint64(10)).Return(nil)
	taskRepo.On("GetResponseByID", ctx, uint64(99)).Return(taskResp, nil)

	resp, err := svc.CreateTask(ctx, userID, req)
	require.NoError(t, err)
	assert.Equal(t, uint64(99), resp.ID)

	teamRepo.AssertExpectations(t)
	taskRepo.AssertExpectations(t)
	taskCache.AssertExpectations(t)
}

func TestCreateTask_NotTeamMember(t *testing.T) {
	taskRepo := new(testmocks.MockTaskRepository)
	teamRepo := new(testmocks.MockTeamRepository)
	taskCache := new(testmocks.MockTaskCacher)
	svc := newTaskSvc(taskRepo, teamRepo, taskCache)

	ctx := context.Background()
	teamRepo.On("IsMember", ctx, uint64(10), uint64(1)).Return(false, nil)

	_, err := svc.CreateTask(ctx, 1, models.CreateTaskRequest{TeamID: 10, Title: "X"})
	require.Error(t, err)
	assert.True(t, errors.Is(err, service.ErrTaskAccessDenied))

	teamRepo.AssertExpectations(t)
	taskRepo.AssertNotCalled(t, "Create")
}

// ── UpdateTask ────────────────────────────────────────────────────────────────

func TestUpdateTask_RecordsHistory(t *testing.T) {
	taskRepo := new(testmocks.MockTaskRepository)
	teamRepo := new(testmocks.MockTeamRepository)
	taskCache := new(testmocks.MockTaskCacher)
	svc := newTaskSvc(taskRepo, teamRepo, taskCache)

	ctx := context.Background()
	userID := uint64(1)
	taskID := uint64(5)

	existing := &models.Task{
		ID:     taskID,
		Title:  "Old title",
		Status: "todo",
		TeamID: 10,
	}
	newTitle := "New title"
	req := models.UpdateTaskRequest{Title: &newTitle}
	updatedResp := &models.TaskResponse{ID: taskID, Title: newTitle, TeamID: 10}

	taskRepo.On("GetByID", ctx, taskID).Return(existing, nil)
	teamRepo.On("IsMember", ctx, uint64(10), userID).Return(true, nil)
	taskRepo.On("Update", ctx, mock.AnythingOfType("*models.Task")).Return(nil)
	taskRepo.On("AddHistoryEntry", ctx, mock.MatchedBy(func(h models.TaskHistory) bool {
		return h.FieldName == "title" && h.OldValue == "Old title" && h.NewValue == "New title"
	})).Return(nil)
	taskCache.On("InvalidateTeamTasks", ctx, uint64(10)).Return(nil)
	taskRepo.On("GetResponseByID", ctx, taskID).Return(updatedResp, nil)

	resp, err := svc.UpdateTask(ctx, userID, taskID, req)
	require.NoError(t, err)
	assert.Equal(t, "New title", resp.Title)

	taskRepo.AssertExpectations(t)
	teamRepo.AssertExpectations(t)
	taskCache.AssertExpectations(t)
}

// ── ListTasks ─────────────────────────────────────────────────────────────────

func TestListTasks_CacheHit(t *testing.T) {
	taskRepo := new(testmocks.MockTaskRepository)
	teamRepo := new(testmocks.MockTeamRepository)
	taskCache := new(testmocks.MockTaskCacher)
	svc := newTaskSvc(taskRepo, teamRepo, taskCache)

	ctx := context.Background()
	userID := uint64(1)
	filter := models.TaskFilter{TeamID: 10}

	teamRepo.On("IsMember", ctx, uint64(10), userID).Return(true, nil)
	taskCache.On("GetTaskList", ctx, "tasks:team:10:page:1:size:20", mock.Anything).
		Return(true, nil).
		Run(func(args mock.Arguments) {
			dest := args.Get(2).(*models.TaskListResponse)
			dest.Total = 3
			dest.Items = []models.TaskResponse{{ID: 1}, {ID: 2}, {ID: 3}}
		})

	resp, err := svc.ListTasks(ctx, userID, filter, 1, 20)
	require.NoError(t, err)
	assert.Equal(t, 3, resp.Total)

	taskRepo.AssertNotCalled(t, "List")
	taskCache.AssertExpectations(t)
}

func TestListTasks_CacheMiss(t *testing.T) {
	taskRepo := new(testmocks.MockTaskRepository)
	teamRepo := new(testmocks.MockTeamRepository)
	taskCache := new(testmocks.MockTaskCacher)
	svc := newTaskSvc(taskRepo, teamRepo, taskCache)

	ctx := context.Background()
	userID := uint64(1)
	filter := models.TaskFilter{TeamID: 10}
	items := []models.TaskResponse{{ID: 1, Title: "Task 1"}}

	teamRepo.On("IsMember", ctx, uint64(10), userID).Return(true, nil)
	taskCache.On("GetTaskList", ctx, "tasks:team:10:page:1:size:10", mock.Anything).
		Return(false, nil)
	taskRepo.On("List", ctx, filter, 1, 10).Return(items, 1, nil)
	taskCache.On("SetTaskList", ctx, "tasks:team:10:page:1:size:10", mock.Anything, mock.Anything).
		Return(nil)

	resp, err := svc.ListTasks(ctx, userID, filter, 1, 10)
	require.NoError(t, err)
	assert.Equal(t, 1, resp.Total)
	assert.Len(t, resp.Items, 1)

	taskRepo.AssertExpectations(t)
	taskCache.AssertExpectations(t)
}

// ── GetTask ───────────────────────────────────────────────────────────────────

func TestGetTask_NotFound(t *testing.T) {
	taskRepo := new(testmocks.MockTaskRepository)
	teamRepo := new(testmocks.MockTeamRepository)
	taskCache := new(testmocks.MockTaskCacher)
	svc := newTaskSvc(taskRepo, teamRepo, taskCache)

	ctx := context.Background()
	taskRepo.On("GetResponseByID", ctx, uint64(999)).Return(nil, repository.ErrNotFound)

	_, err := svc.GetTask(ctx, 1, 999)
	require.Error(t, err)
	assert.True(t, errors.Is(err, service.ErrTaskNotFound))
}

package mocks

import (
	"context"
	"time"

	"github.com/stretchr/testify/mock"
)

// ── MockTaskCacher ────────────────────────────────────────────────────────────

type MockTaskCacher struct {
	mock.Mock
}

func (m *MockTaskCacher) SetTaskList(ctx context.Context, key string, data interface{}, ttl time.Duration) error {
	args := m.Called(ctx, key, data, ttl)
	return args.Error(0)
}

func (m *MockTaskCacher) GetTaskList(ctx context.Context, key string, dest interface{}) (bool, error) {
	args := m.Called(ctx, key, dest)
	return args.Bool(0), args.Error(1)
}

func (m *MockTaskCacher) InvalidateTeamTasks(ctx context.Context, teamID uint64) error {
	args := m.Called(ctx, teamID)
	return args.Error(0)
}

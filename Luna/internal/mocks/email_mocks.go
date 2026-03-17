package mocks

import "github.com/stretchr/testify/mock"

// ── MockEmailService ──────────────────────────────────────────────────────────

type MockEmailService struct {
	mock.Mock
}

func (m *MockEmailService) SendInvite(to, teamName string) error {
	args := m.Called(to, teamName)
	return args.Error(0)
}

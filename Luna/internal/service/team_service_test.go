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
	"github.com/egortujmukov/luna/internal/service"
)

func newTeamSvc(
	teamRepo *testmocks.MockTeamRepository,
	userRepo *testmocks.MockUserRepository,
	emailSvc *testmocks.MockEmailService,
) service.TeamService {
	return service.NewTeamService(teamRepo, userRepo, emailSvc)
}

// ── CreateTeam ────────────────────────────────────────────────────────────────

func TestCreateTeam_Success(t *testing.T) {
	teamRepo := new(testmocks.MockTeamRepository)
	userRepo := new(testmocks.MockUserRepository)
	emailSvc := new(testmocks.MockEmailService)
	svc := newTeamSvc(teamRepo, userRepo, emailSvc)

	ctx := context.Background()
	creatorID := uint64(1)
	req := models.CreateTeamRequest{Name: "Avengers"}

	createdTeam := &models.Team{ID: 5, Name: "Avengers", CreatedBy: creatorID}

	teamRepo.On("Create", ctx, mock.MatchedBy(func(t *models.Team) bool {
		return t.Name == "Avengers" && t.CreatedBy == creatorID
	})).Return(createdTeam, nil)
	teamRepo.On("AddMember", ctx, uint64(5), creatorID, "owner").Return(nil)

	resp, err := svc.CreateTeam(ctx, creatorID, req)
	require.NoError(t, err)
	assert.Equal(t, uint64(5), resp.ID)
	assert.Equal(t, "Avengers", resp.Name)

	teamRepo.AssertExpectations(t)
}

// ── InviteUser ────────────────────────────────────────────────────────────────

func TestInviteUser_NotOwnerOrAdmin(t *testing.T) {
	teamRepo := new(testmocks.MockTeamRepository)
	userRepo := new(testmocks.MockUserRepository)
	emailSvc := new(testmocks.MockEmailService)
	svc := newTeamSvc(teamRepo, userRepo, emailSvc)

	ctx := context.Background()
	inviterID := uint64(2)
	teamID := uint64(5)

	team := &models.Team{ID: teamID, Name: "Avengers"}
	inviterMember := &models.TeamMember{UserID: inviterID, TeamID: teamID, Role: "member"}

	teamRepo.On("GetByID", ctx, teamID).Return(team, nil)
	teamRepo.On("GetMember", ctx, teamID, inviterID).Return(inviterMember, nil)

	err := svc.InviteUser(ctx, inviterID, teamID, models.InviteUserRequest{
		Email: "new@example.com",
		Role:  "member",
	})
	require.Error(t, err)
	assert.True(t, errors.Is(err, service.ErrInsufficientPermissions))

	teamRepo.AssertExpectations(t)
	userRepo.AssertNotCalled(t, "GetByEmail")
}

func TestInviteUser_CircuitBreakerOpen(t *testing.T) {
	teamRepo := new(testmocks.MockTeamRepository)
	userRepo := new(testmocks.MockUserRepository)
	// Wrap the mock email in the production circuit breaker.
	innerEmail := new(testmocks.MockEmailService)
	emailSvcWithCB := service.NewCircuitBreakerEmailService(innerEmail)
	svc := service.NewTeamService(teamRepo, userRepo, emailSvcWithCB)

	ctx := context.Background()
	inviterID := uint64(1)
	teamID := uint64(5)

	team := &models.Team{ID: teamID, Name: "Avengers"}
	inviterMember := &models.TeamMember{UserID: inviterID, TeamID: teamID, Role: "owner"}
	invitedUser := &models.User{ID: 99, Email: "new@example.com"}

	teamRepo.On("GetByID", ctx, teamID).Return(team, nil)
	teamRepo.On("GetMember", ctx, teamID, inviterID).Return(inviterMember, nil)
	userRepo.On("GetByEmail", ctx, "new@example.com").Return(invitedUser, nil)
	teamRepo.On("IsMember", ctx, teamID, uint64(99)).Return(false, nil)
	teamRepo.On("AddMember", ctx, teamID, uint64(99), "member").Return(nil)

	// Make the inner mock always fail so the circuit breaker trips (needs 5 consecutive).
	innerEmail.On("SendInvite", mock.Anything, mock.Anything).
		Return(errors.New("smtp failure"))

	// Trip the breaker by calling it directly 5 times.
	for i := 0; i < 5; i++ {
		_ = emailSvcWithCB.SendInvite("trip@x.com", "trip")
	}

	// InviteUser should still succeed — email errors are non-fatal.
	err := svc.InviteUser(ctx, inviterID, teamID, models.InviteUserRequest{
		Email: "new@example.com",
		Role:  "member",
	})
	require.NoError(t, err, "InviteUser must succeed even when circuit breaker is open")

	teamRepo.AssertExpectations(t)
}

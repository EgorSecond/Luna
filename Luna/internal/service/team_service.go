package service

import (
	"context"
	"errors"
	"fmt"
	"log/slog"

	"github.com/sony/gobreaker"

	"github.com/egortujmukov/luna/internal/models"
	"github.com/egortujmukov/luna/internal/repository"
)

// Sentinel errors for team operations.
var (
	ErrTeamNotFound             = errors.New("team not found")
	ErrNotTeamMember            = errors.New("not a team member")
	ErrInsufficientPermissions  = errors.New("insufficient permissions")
	ErrAlreadyTeamMember        = errors.New("user is already a team member")
	ErrUserNotFound             = errors.New("user not found")
)

// TeamService defines business logic around teams and their members.
type TeamService interface {
	CreateTeam(ctx context.Context, creatorID uint64, req models.CreateTeamRequest) (*models.TeamResponse, error)
	GetUserTeams(ctx context.Context, userID uint64) ([]models.TeamResponse, error)
	InviteUser(ctx context.Context, inviterID, teamID uint64, req models.InviteUserRequest) error
	GetTeamMembers(ctx context.Context, requesterID, teamID uint64) ([]models.TeamMemberResponse, error)
}

type teamService struct {
	teamRepo repository.TeamRepository
	userRepo repository.UserRepository
	emailSvc EmailService
}

func NewTeamService(
	teamRepo repository.TeamRepository,
	userRepo repository.UserRepository,
	emailSvc EmailService,
) TeamService {
	return &teamService{
		teamRepo: teamRepo,
		userRepo: userRepo,
		emailSvc: emailSvc,
	}
}

// CreateTeam creates a new team and automatically adds the creator as owner.
func (s *teamService) CreateTeam(
	ctx context.Context,
	creatorID uint64,
	req models.CreateTeamRequest,
) (*models.TeamResponse, error) {
	team := &models.Team{
		Name:        req.Name,
		Description: req.Description,
		CreatedBy:   creatorID,
	}

	team, err := s.teamRepo.Create(ctx, team)
	if err != nil {
		return nil, fmt.Errorf("create team: %w", err)
	}

	if err := s.teamRepo.AddMember(ctx, team.ID, creatorID, "owner"); err != nil {
		return nil, fmt.Errorf("create team add owner: %w", err)
	}

	return teamToResponse(team), nil
}

// GetUserTeams returns all teams the user belongs to.
func (s *teamService) GetUserTeams(ctx context.Context, userID uint64) ([]models.TeamResponse, error) {
	teams, err := s.teamRepo.GetUserTeams(ctx, userID)
	if err != nil {
		return nil, fmt.Errorf("get user teams: %w", err)
	}

	resp := make([]models.TeamResponse, len(teams))
	for i, t := range teams {
		resp[i] = *teamToResponse(&t)
	}
	return resp, nil
}

// InviteUser adds an existing user to the team.
//
// Rules:
//  1. inviter must be owner or admin
//  2. invited user must exist (looked up by email)
//  3. invited user must not already be a member
//
// Email notification is best-effort: failures (including an open circuit) are
// logged but do NOT cause the operation to fail.
func (s *teamService) InviteUser(
	ctx context.Context,
	inviterID, teamID uint64,
	req models.InviteUserRequest,
) error {
	// 1. Verify team exists.
	team, err := s.teamRepo.GetByID(ctx, teamID)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			return fmt.Errorf("invite user: %w", ErrTeamNotFound)
		}
		return fmt.Errorf("invite user get team: %w", err)
	}

	// 2. Verify inviter has owner or admin role.
	inviterMember, err := s.teamRepo.GetMember(ctx, teamID, inviterID)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			return fmt.Errorf("invite user: %w", ErrNotTeamMember)
		}
		return fmt.Errorf("invite user get inviter member: %w", err)
	}
	if inviterMember.Role != "owner" && inviterMember.Role != "admin" {
		return fmt.Errorf("invite user: %w", ErrInsufficientPermissions)
	}

	// 3. Find the user to invite.
	invitedUser, err := s.userRepo.GetByEmail(ctx, req.Email)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			return fmt.Errorf("invite user: %w", ErrUserNotFound)
		}
		return fmt.Errorf("invite user get invited user: %w", err)
	}

	// 4. Ensure they aren't already a member.
	already, err := s.teamRepo.IsMember(ctx, teamID, invitedUser.ID)
	if err != nil {
		return fmt.Errorf("invite user check membership: %w", err)
	}
	if already {
		return fmt.Errorf("invite user: %w", ErrAlreadyTeamMember)
	}

	// 5. Add with the requested role (defaults to "member").
	role := req.Role
	if role == "" {
		role = "member"
	}
	if err := s.teamRepo.AddMember(ctx, teamID, invitedUser.ID, role); err != nil {
		if errors.Is(err, repository.ErrDuplicate) {
			return fmt.Errorf("invite user: %w", ErrAlreadyTeamMember)
		}
		return fmt.Errorf("invite user add member: %w", err)
	}

	// 6. Fire-and-forget email notification.
	// Circuit-breaker failures and SMTP errors are non-fatal: we log and move on.
	go s.sendInviteEmail(invitedUser.Email, team.Name)

	return nil
}

// GetTeamMembers returns all members of a team; only team members may call this.
func (s *teamService) GetTeamMembers(
	ctx context.Context,
	requesterID, teamID uint64,
) ([]models.TeamMemberResponse, error) {
	// Verify requester is a member.
	ok, err := s.teamRepo.IsMember(ctx, teamID, requesterID)
	if err != nil {
		return nil, fmt.Errorf("get team members check access: %w", err)
	}
	if !ok {
		return nil, fmt.Errorf("get team members: %w", ErrNotTeamMember)
	}

	members, err := s.teamRepo.GetMembers(ctx, teamID)
	if err != nil {
		return nil, fmt.Errorf("get team members: %w", err)
	}

	resp := make([]models.TeamMemberResponse, len(members))
	for i, m := range members {
		resp[i] = memberToResponse(&m)
	}
	return resp, nil
}

// ── helpers ───────────────────────────────────────────────────────────────────

// sendInviteEmail sends the invite mail and logs any error without propagating it.
// Distinguishes between a tripped circuit breaker and a regular SMTP failure.
func (s *teamService) sendInviteEmail(to, teamName string) {
	err := s.emailSvc.SendInvite(to, teamName)
	if err == nil {
		return
	}

	// gobreaker wraps ErrOpenState / ErrTooManyRequests; check both.
	if errors.Is(err, gobreaker.ErrOpenState) || errors.Is(err, gobreaker.ErrTooManyRequests) {
		slog.Warn("invite email skipped: circuit breaker open",
			"to", to, "team", teamName)
	} else {
		slog.Warn("invite email delivery failed (non-fatal)",
			"to", to, "team", teamName, "err", err)
	}
}

func teamToResponse(t *models.Team) *models.TeamResponse {
	return &models.TeamResponse{
		ID:          t.ID,
		Name:        t.Name,
		Description: t.Description,
		CreatedBy:   t.CreatedBy,
		CreatedAt:   t.CreatedAt,
	}
}

func memberToResponse(m *models.TeamMember) models.TeamMemberResponse {
	return models.TeamMemberResponse{
		UserID:   m.UserID,
		TeamID:   m.TeamID,
		Role:     m.Role,
		JoinedAt: m.JoinedAt,
		Username: m.Username,
		Email:    m.Email,
	}
}

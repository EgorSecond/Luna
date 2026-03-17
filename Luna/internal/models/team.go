package models

import "time"

// Team mirrors the teams DB table.
type Team struct {
	ID          uint64    `db:"id"`
	Name        string    `db:"name"`
	Description string    `db:"description"` // may be empty (NULL in DB)
	CreatedBy   uint64    `db:"created_by"`
	CreatedAt   time.Time `db:"created_at"`
	UpdatedAt   time.Time `db:"updated_at"`
}

// TeamMember mirrors the team_members DB table.
// Username and Email are populated only by JOIN queries (GetMembers).
type TeamMember struct {
	ID       uint64    `db:"id"`
	TeamID   uint64    `db:"team_id"`
	UserID   uint64    `db:"user_id"`
	Role     string    `db:"role"` // owner | admin | member
	JoinedAt time.Time `db:"joined_at"`
	// Enriched fields (set via JOIN with users table)
	Username string `db:"username"`
	Email    string `db:"email"`
}

// ── Request payloads ──────────────────────────────────────────────────────────

type CreateTeamRequest struct {
	Name        string `json:"name"        binding:"required,min=2,max=100"`
	Description string `json:"description" binding:"max=1000"`
}

// InviteUserRequest invites an existing user by email.
// Role defaults to "member" if omitted; "owner" cannot be assigned via invite.
type InviteUserRequest struct {
	Email string `json:"email" binding:"required,email"`
	Role  string `json:"role"  binding:"omitempty,oneof=admin member"`
}

// ── Response payloads ─────────────────────────────────────────────────────────

type TeamResponse struct {
	ID          uint64    `json:"id"`
	Name        string    `json:"name"`
	Description string    `json:"description"`
	CreatedBy   uint64    `json:"created_by"`
	CreatedAt   time.Time `json:"created_at"`
}

type TeamMemberResponse struct {
	UserID   uint64    `json:"user_id"`
	TeamID   uint64    `json:"team_id"`
	Role     string    `json:"role"`
	JoinedAt time.Time `json:"joined_at"`
	Username string    `json:"username"`
	Email    string    `json:"email"`
}

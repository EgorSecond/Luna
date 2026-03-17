package repository

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	mysqldriver "github.com/go-sql-driver/mysql"

	"github.com/egortujmukov/luna/internal/models"
)

// TeamRepository defines all DB operations for teams and their members.
type TeamRepository interface {
	Create(ctx context.Context, team *models.Team) (*models.Team, error)
	GetByID(ctx context.Context, id uint64) (*models.Team, error)
	GetUserTeams(ctx context.Context, userID uint64) ([]models.Team, error)

	AddMember(ctx context.Context, teamID, userID uint64, role string) error
	GetMember(ctx context.Context, teamID, userID uint64) (*models.TeamMember, error)
	GetMembers(ctx context.Context, teamID uint64) ([]models.TeamMember, error)
	IsMember(ctx context.Context, teamID, userID uint64) (bool, error)
	UpdateMemberRole(ctx context.Context, teamID, userID uint64, role string) error
}

type mysqlTeamRepository struct {
	db *sql.DB
}

func NewTeamRepository(db *sql.DB) TeamRepository {
	return &mysqlTeamRepository{db: db}
}

// ── Team CRUD ─────────────────────────────────────────────────────────────────

func (r *mysqlTeamRepository) Create(ctx context.Context, team *models.Team) (*models.Team, error) {
	now := time.Now().UTC()
	const query = `
		INSERT INTO teams (name, description, created_by, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?)`

	res, err := r.db.ExecContext(ctx, query,
		team.Name, nullableString(team.Description), team.CreatedBy, now, now)
	if err != nil {
		return nil, fmt.Errorf("create team: %w", err)
	}

	id, err := res.LastInsertId()
	if err != nil {
		return nil, fmt.Errorf("create team last id: %w", err)
	}

	team.ID = uint64(id)
	team.CreatedAt = now
	team.UpdatedAt = now
	return team, nil
}

func (r *mysqlTeamRepository) GetByID(ctx context.Context, id uint64) (*models.Team, error) {
	const query = `
		SELECT id, name, COALESCE(description, ''), created_by, created_at, updated_at
		FROM teams WHERE id = ?`

	team := &models.Team{}
	err := r.db.QueryRowContext(ctx, query, id).Scan(
		&team.ID, &team.Name, &team.Description,
		&team.CreatedBy, &team.CreatedAt, &team.UpdatedAt,
	)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, fmt.Errorf("get team by id: %w", ErrNotFound)
		}
		return nil, fmt.Errorf("get team by id: %w", err)
	}
	return team, nil
}

// GetUserTeams returns every team where userID appears in team_members.
func (r *mysqlTeamRepository) GetUserTeams(ctx context.Context, userID uint64) ([]models.Team, error) {
	const query = `
		SELECT t.id, t.name, COALESCE(t.description, ''), t.created_by, t.created_at, t.updated_at
		FROM teams t
		INNER JOIN team_members tm ON t.id = tm.team_id
		WHERE tm.user_id = ?
		ORDER BY t.created_at DESC`

	rows, err := r.db.QueryContext(ctx, query, userID)
	if err != nil {
		return nil, fmt.Errorf("get user teams query: %w", err)
	}
	defer rows.Close()

	var teams []models.Team
	for rows.Next() {
		var t models.Team
		if err := rows.Scan(
			&t.ID, &t.Name, &t.Description,
			&t.CreatedBy, &t.CreatedAt, &t.UpdatedAt,
		); err != nil {
			return nil, fmt.Errorf("get user teams scan: %w", err)
		}
		teams = append(teams, t)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("get user teams rows: %w", err)
	}
	return teams, nil
}

// ── Team member operations ────────────────────────────────────────────────────

func (r *mysqlTeamRepository) AddMember(ctx context.Context, teamID, userID uint64, role string) error {
	const query = `
		INSERT INTO team_members (team_id, user_id, role, joined_at)
		VALUES (?, ?, ?, ?)`

	_, err := r.db.ExecContext(ctx, query, teamID, userID, role, time.Now().UTC())
	if err != nil {
		var me *mysqldriver.MySQLError
		if errors.As(err, &me) && me.Number == 1062 {
			return fmt.Errorf("add member: %w", ErrDuplicate)
		}
		return fmt.Errorf("add member: %w", err)
	}
	return nil
}

// GetMember returns a single team_members row; ErrNotFound if absent.
func (r *mysqlTeamRepository) GetMember(ctx context.Context, teamID, userID uint64) (*models.TeamMember, error) {
	const query = `
		SELECT tm.id, tm.team_id, tm.user_id, tm.role, tm.joined_at,
		       u.username, u.email
		FROM team_members tm
		INNER JOIN users u ON tm.user_id = u.id
		WHERE tm.team_id = ? AND tm.user_id = ?`

	m := &models.TeamMember{}
	err := r.db.QueryRowContext(ctx, query, teamID, userID).Scan(
		&m.ID, &m.TeamID, &m.UserID, &m.Role, &m.JoinedAt,
		&m.Username, &m.Email,
	)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, fmt.Errorf("get member: %w", ErrNotFound)
		}
		return nil, fmt.Errorf("get member: %w", err)
	}
	return m, nil
}

// GetMembers returns all members of a team, enriched with user info via JOIN.
func (r *mysqlTeamRepository) GetMembers(ctx context.Context, teamID uint64) ([]models.TeamMember, error) {
	const query = `
		SELECT tm.id, tm.team_id, tm.user_id, tm.role, tm.joined_at,
		       u.username, u.email
		FROM team_members tm
		INNER JOIN users u ON tm.user_id = u.id
		WHERE tm.team_id = ?
		ORDER BY
		  FIELD(tm.role, 'owner', 'admin', 'member'),
		  tm.joined_at ASC`

	rows, err := r.db.QueryContext(ctx, query, teamID)
	if err != nil {
		return nil, fmt.Errorf("get members query: %w", err)
	}
	defer rows.Close()

	var members []models.TeamMember
	for rows.Next() {
		var m models.TeamMember
		if err := rows.Scan(
			&m.ID, &m.TeamID, &m.UserID, &m.Role, &m.JoinedAt,
			&m.Username, &m.Email,
		); err != nil {
			return nil, fmt.Errorf("get members scan: %w", err)
		}
		members = append(members, m)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("get members rows: %w", err)
	}
	return members, nil
}

func (r *mysqlTeamRepository) IsMember(ctx context.Context, teamID, userID uint64) (bool, error) {
	const query = `SELECT 1 FROM team_members WHERE team_id = ? AND user_id = ? LIMIT 1`

	var dummy int
	err := r.db.QueryRowContext(ctx, query, teamID, userID).Scan(&dummy)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return false, nil
		}
		return false, fmt.Errorf("is member: %w", err)
	}
	return true, nil
}

func (r *mysqlTeamRepository) UpdateMemberRole(ctx context.Context, teamID, userID uint64, role string) error {
	const query = `UPDATE team_members SET role = ? WHERE team_id = ? AND user_id = ?`

	res, err := r.db.ExecContext(ctx, query, role, teamID, userID)
	if err != nil {
		return fmt.Errorf("update member role: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("update member role rows affected: %w", err)
	}
	if n == 0 {
		return fmt.Errorf("update member role: %w", ErrNotFound)
	}
	return nil
}

// nullableString converts an empty Go string to a SQL NULL.
func nullableString(s string) interface{} {
	if s == "" {
		return nil
	}
	return s
}

// Package testutil provides shared helpers and fixtures for tests.
package testutil

import (
	"context"
	"database/sql"
	"fmt"
	"testing"
	"time"

	"github.com/egortujmukov/luna/internal/models"
	"golang.org/x/crypto/bcrypt"
)

// CreateTestUser inserts a user into the DB and returns the populated struct.
// Password is hashed with bcrypt cost 4 (fast for tests).
func CreateTestUser(t *testing.T, db *sql.DB, username, email, password string) *models.User {
	t.Helper()

	hash, err := bcrypt.GenerateFromPassword([]byte(password), 4)
	if err != nil {
		t.Fatalf("hash password: %v", err)
	}

	now := time.Now().UTC()
	res, err := db.ExecContext(context.Background(),
		`INSERT INTO users (username, email, password_hash, created_at, updated_at) VALUES (?, ?, ?, ?, ?)`,
		username, email, string(hash), now, now,
	)
	if err != nil {
		t.Fatalf("insert test user: %v", err)
	}

	id, _ := res.LastInsertId()
	return &models.User{
		ID:           uint64(id),
		Username:     username,
		Email:        email,
		PasswordHash: string(hash),
		CreatedAt:    now,
		UpdatedAt:    now,
	}
}

// CreateTestTeam inserts a team and adds creatorID as owner.
func CreateTestTeam(t *testing.T, db *sql.DB, name string, creatorID uint64) *models.Team {
	t.Helper()

	now := time.Now().UTC()
	res, err := db.ExecContext(context.Background(),
		`INSERT INTO teams (name, description, created_by, created_at, updated_at) VALUES (?, '', ?, ?, ?)`,
		name, creatorID, now, now,
	)
	if err != nil {
		t.Fatalf("insert test team: %v", err)
	}

	teamID, _ := res.LastInsertId()

	_, err = db.ExecContext(context.Background(),
		`INSERT INTO team_members (team_id, user_id, role, joined_at) VALUES (?, ?, 'owner', ?)`,
		teamID, creatorID, now,
	)
	if err != nil {
		t.Fatalf("insert test team owner: %v", err)
	}

	return &models.Team{
		ID:        uint64(teamID),
		Name:      name,
		CreatedBy: creatorID,
		CreatedAt: now,
		UpdatedAt: now,
	}
}

// CreateTestTask inserts a task row and returns the populated struct.
func CreateTestTask(t *testing.T, db *sql.DB, title string, teamID, createdBy uint64) *models.Task {
	t.Helper()

	now := time.Now().UTC()
	res, err := db.ExecContext(context.Background(),
		`INSERT INTO tasks (title, description, status, priority, team_id, created_by, created_at, updated_at)
		 VALUES (?, '', 'todo', 'medium', ?, ?, ?, ?)`,
		title, teamID, createdBy, now, now,
	)
	if err != nil {
		t.Fatalf("insert test task: %v", err)
	}

	id, _ := res.LastInsertId()
	return &models.Task{
		ID:        uint64(id),
		Title:     title,
		Status:    "todo",
		Priority:  "medium",
		TeamID:    teamID,
		CreatedBy: createdBy,
		CreatedAt: now,
		UpdatedAt: now,
	}
}

// UniqueEmail returns a unique email for each test run to avoid conflicts.
func UniqueEmail(prefix string) string {
	return fmt.Sprintf("%s+%d@test.example", prefix, time.Now().UnixNano())
}

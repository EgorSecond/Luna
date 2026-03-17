//go:build integration

package repository_test

import (
	"context"
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/egortujmukov/luna/internal/repository"
	"github.com/egortujmukov/luna/internal/testutil"
)

// ── TestGetTeamStats ──────────────────────────────────────────────────────────

func TestGetTeamStats(t *testing.T) {
	ctx := context.Background()

	user := testutil.CreateTestUser(t, testDB, "statsuser", testutil.UniqueEmail("statsuser"), "pass")
	team := testutil.CreateTestTeam(t, testDB, "StatsTeam", user.ID)
	testutil.CreateTestTask(t, testDB, "t1", team.ID, user.ID)
	testutil.CreateTestTask(t, testDB, "t2", team.ID, user.ID)
	testutil.CreateTestTask(t, testDB, "t3", team.ID, user.ID)

	analyticsRepo := repository.NewAnalyticsRepository(testDB)
	stats, err := analyticsRepo.GetTeamStats(ctx)
	require.NoError(t, err)
	require.NotEmpty(t, stats)

	// Find the team we just created.
	found := false
	for _, s := range stats {
		if s.TeamID == team.ID {
			assert.Equal(t, "StatsTeam", s.TeamName)
			assert.GreaterOrEqual(t, s.MemberCount, 1)
			found = true
		}
	}
	assert.True(t, found, "newly created team should appear in stats")
}

// ── TestGetTopTaskCreators ────────────────────────────────────────────────────

func TestGetTopTaskCreators(t *testing.T) {
	ctx := context.Background()

	owner := testutil.CreateTestUser(t, testDB, "topowner", testutil.UniqueEmail("topowner"), "pass")
	team := testutil.CreateTestTeam(t, testDB, "TopTeam", owner.ID)

	for i := 1; i <= 3; i++ {
		u := testutil.CreateTestUser(t, testDB,
			fmt.Sprintf("topcreator%d", i),
			testutil.UniqueEmail(fmt.Sprintf("top%d", i)),
			"pass",
		)
		_, err := testDB.ExecContext(ctx,
			`INSERT INTO team_members (team_id, user_id, role, joined_at) VALUES (?, ?, 'member', NOW())`,
			team.ID, u.ID,
		)
		require.NoError(t, err)

		for j := 0; j < i; j++ {
			testutil.CreateTestTask(t, testDB,
				fmt.Sprintf("task_%d_%d", i, j),
				team.ID, u.ID,
			)
		}
	}

	analyticsRepo := repository.NewAnalyticsRepository(testDB)
	creators, err := analyticsRepo.GetTopTaskCreators(ctx)
	require.NoError(t, err)

	// Filter to our team.
	var teamCreators []interface{}
	for _, c := range creators {
		if c.TeamID == team.ID {
			teamCreators = append(teamCreators, c)
		}
	}
	assert.NotEmpty(t, teamCreators)
}

// ── TestGetOrphanedAssignees ──────────────────────────────────────────────────

func TestGetOrphanedAssignees(t *testing.T) {
	ctx := context.Background()

	owner := testutil.CreateTestUser(t, testDB, "orphowner", testutil.UniqueEmail("orphowner"), "pass")
	team := testutil.CreateTestTeam(t, testDB, "OrphTeam", owner.ID)
	orphan := testutil.CreateTestUser(t, testDB, "orphan", testutil.UniqueEmail("orphan"), "pass")

	// Add orphan to team, assign a task, then remove them.
	_, err := testDB.ExecContext(ctx,
		`INSERT INTO team_members (team_id, user_id, role, joined_at) VALUES (?, ?, 'member', NOW())`,
		team.ID, orphan.ID,
	)
	require.NoError(t, err)

	task := testutil.CreateTestTask(t, testDB, "Orphaned task", team.ID, owner.ID)
	_, err = testDB.ExecContext(ctx,
		`UPDATE tasks SET assignee_id = ? WHERE id = ?`,
		orphan.ID, task.ID,
	)
	require.NoError(t, err)

	// Remove orphan from team — now they're an orphaned assignee.
	_, err = testDB.ExecContext(ctx,
		`DELETE FROM team_members WHERE team_id = ? AND user_id = ?`,
		team.ID, orphan.ID,
	)
	require.NoError(t, err)

	analyticsRepo := repository.NewAnalyticsRepository(testDB)
	orphans, err := analyticsRepo.GetOrphanedAssignees(ctx)
	require.NoError(t, err)

	found := false
	for _, o := range orphans {
		if o.AssigneeID == orphan.ID && o.TeamID == team.ID {
			found = true
			break
		}
	}
	assert.True(t, found, "orphaned assignee must appear in results")
}

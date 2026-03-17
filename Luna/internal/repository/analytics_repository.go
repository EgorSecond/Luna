package repository

import (
	"context"
	"database/sql"
	"fmt"

	"github.com/egortujmukov/luna/internal/models"
)

// AnalyticsRepository exposes the three reporting queries.
type AnalyticsRepository interface {
	GetTeamStats(ctx context.Context) ([]models.TeamStats, error)
	GetTopTaskCreators(ctx context.Context) ([]models.TopCreator, error)
	GetOrphanedAssignees(ctx context.Context) ([]models.OrphanedTask, error)
}

type mysqlAnalyticsRepository struct {
	db *sql.DB
}

func NewAnalyticsRepository(db *sql.DB) AnalyticsRepository {
	return &mysqlAnalyticsRepository{db: db}
}

// ── Query A ───────────────────────────────────────────────────────────────────
// GetTeamStats joins teams → team_members → tasks.
// Returns, for every team:
//   - distinct member count
//   - count of tasks that reached 'done' status in the last 7 days
//
// The conditional COUNT uses a CASE expression so we don't need a subquery.
func (r *mysqlAnalyticsRepository) GetTeamStats(ctx context.Context) ([]models.TeamStats, error) {
	const query = `
		SELECT
		    t.id,
		    t.name,
		    COUNT(DISTINCT tm.user_id)                                           AS member_count,
		    COUNT(DISTINCT CASE
		        WHEN tk.status = 'done'
		         AND tk.updated_at >= DATE_SUB(NOW(), INTERVAL 7 DAY)
		        THEN tk.id
		    END)                                                                 AS done_tasks_last_7_days
		FROM teams t
		LEFT JOIN team_members tm ON t.id = tm.team_id
		LEFT JOIN tasks        tk ON t.id = tk.team_id
		GROUP BY t.id, t.name
		ORDER BY done_tasks_last_7_days DESC`

	rows, err := r.db.QueryContext(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("get team stats query: %w", err)
	}
	defer rows.Close()

	var stats []models.TeamStats
	for rows.Next() {
		var s models.TeamStats
		if err := rows.Scan(&s.TeamID, &s.TeamName, &s.MemberCount, &s.DoneTasksLast7Days); err != nil {
			return nil, fmt.Errorf("get team stats scan: %w", err)
		}
		stats = append(stats, s)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("get team stats rows: %w", err)
	}
	return stats, nil
}

// ── Query B ───────────────────────────────────────────────────────────────────
// GetTopTaskCreators uses the window function RANK() OVER (PARTITION BY team_id)
// to rank users by their task-creation count within each team over the last 30 days.
// Only users ranked 1-3 are returned.
//
// Requires MySQL 8.0+ for window-function support.
func (r *mysqlAnalyticsRepository) GetTopTaskCreators(ctx context.Context) ([]models.TopCreator, error) {
	const query = `
		SELECT
		    team_id,
		    team_name,
		    user_id,
		    username,
		    task_count,
		    rank_in_team
		FROM (
		    SELECT
		        t.team_id,
		        tm_name.name                                                         AS team_name,
		        t.created_by                                                         AS user_id,
		        u.username,
		        COUNT(*)                                                              AS task_count,
		        RANK() OVER (
		            PARTITION BY t.team_id
		            ORDER BY COUNT(*) DESC
		        )                                                                    AS rank_in_team
		    FROM  tasks  t
		    JOIN  users  u       ON t.created_by  = u.id
		    JOIN  teams  tm_name ON t.team_id     = tm_name.id
		    WHERE t.created_at >= DATE_SUB(NOW(), INTERVAL 30 DAY)
		    GROUP BY t.team_id, tm_name.name, t.created_by, u.username
		) ranked
		WHERE rank_in_team <= 3
		ORDER BY team_id, rank_in_team`

	rows, err := r.db.QueryContext(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("get top task creators query: %w", err)
	}
	defer rows.Close()

	var creators []models.TopCreator
	for rows.Next() {
		var c models.TopCreator
		if err := rows.Scan(
			&c.TeamID, &c.TeamName,
			&c.UserID, &c.Username,
			&c.TaskCount, &c.RankInTeam,
		); err != nil {
			return nil, fmt.Errorf("get top task creators scan: %w", err)
		}
		creators = append(creators, c)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("get top task creators rows: %w", err)
	}
	return creators, nil
}

// ── Query C ───────────────────────────────────────────────────────────────────
// GetOrphanedAssignees finds tasks where the assignee is no longer a member of
// the task's team, which represents a data-integrity violation.
// The NOT EXISTS correlated subquery is efficient when the composite index
// idx_team_members_team_id + idx_team_members_user_id is present.
func (r *mysqlAnalyticsRepository) GetOrphanedAssignees(ctx context.Context) ([]models.OrphanedTask, error) {
	const query = `
		SELECT
		    tk.id          AS task_id,
		    tk.title,
		    tk.team_id,
		    t.name         AS team_name,
		    tk.assignee_id,
		    u.username     AS assignee_username
		FROM  tasks  tk
		JOIN  teams  t  ON tk.team_id     = t.id
		JOIN  users  u  ON tk.assignee_id = u.id
		WHERE tk.assignee_id IS NOT NULL
		  AND NOT EXISTS (
		      SELECT 1
		      FROM   team_members tm
		      WHERE  tm.team_id = tk.team_id
		        AND  tm.user_id = tk.assignee_id
		  )
		ORDER BY tk.team_id, tk.id`

	rows, err := r.db.QueryContext(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("get orphaned assignees query: %w", err)
	}
	defer rows.Close()

	var orphans []models.OrphanedTask
	for rows.Next() {
		var o models.OrphanedTask
		if err := rows.Scan(
			&o.TaskID, &o.Title,
			&o.TeamID, &o.TeamName,
			&o.AssigneeID, &o.AssigneeUsername,
		); err != nil {
			return nil, fmt.Errorf("get orphaned assignees scan: %w", err)
		}
		orphans = append(orphans, o)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("get orphaned assignees rows: %w", err)
	}
	return orphans, nil
}

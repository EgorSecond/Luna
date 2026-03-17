package models

// TeamStats is returned by Query A:
// team name + distinct member count + done-tasks count in the last 7 days.
type TeamStats struct {
	TeamID              uint64 `json:"team_id"`
	TeamName            string `json:"team_name"`
	MemberCount         int    `json:"member_count"`
	DoneTasksLast7Days  int    `json:"done_tasks_last_7_days"`
}

// TopCreator is one row of Query B:
// top-3 task creators per team over the last 30 days, ranked by task count.
type TopCreator struct {
	TeamID      uint64 `json:"team_id"`
	TeamName    string `json:"team_name"`
	UserID      uint64 `json:"user_id"`
	Username    string `json:"username"`
	TaskCount   int    `json:"task_count"`
	RankInTeam  int    `json:"rank_in_team"`
}

// OrphanedTask is one row of Query C:
// a task whose assignee is no longer a member of the task's team.
type OrphanedTask struct {
	TaskID              uint64 `json:"task_id"`
	Title               string `json:"title"`
	TeamID              uint64 `json:"team_id"`
	TeamName            string `json:"team_name"`
	AssigneeID          uint64 `json:"assignee_id"`
	AssigneeUsername    string `json:"assignee_username"`
}

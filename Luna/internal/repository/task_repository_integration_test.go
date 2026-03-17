//go:build integration

package repository_test

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"testing"
	"time"

	_ "github.com/go-sql-driver/mysql"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/modules/mysql"

	"github.com/egortujmukov/luna/internal/models"
	"github.com/egortujmukov/luna/internal/repository"
	"github.com/egortujmukov/luna/internal/testutil"
)

var testDB *sql.DB

func TestMain(m *testing.M) {
	ctx := context.Background()

	mysqlContainer, err := mysql.Run(ctx,
		"mysql:8.0",
		mysql.WithDatabase("testdb"),
		mysql.WithUsername("root"),
		mysql.WithPassword("secret"),
	)
	if err != nil {
		fmt.Printf("start mysql container: %v\n", err)
		os.Exit(1)
	}
	defer func() {
		if err := testcontainers.TerminateContainer(mysqlContainer); err != nil {
			fmt.Printf("terminate mysql container: %v\n", err)
		}
	}()

	dsn, err := mysqlContainer.ConnectionString(ctx, "parseTime=true")
	if err != nil {
		fmt.Printf("get dsn: %v\n", err)
		os.Exit(1)
	}

	testDB, err = sql.Open("mysql", dsn)
	if err != nil {
		fmt.Printf("open db: %v\n", err)
		os.Exit(1)
	}
	defer testDB.Close()

	// Wait for MySQL to be ready.
	for i := 0; i < 30; i++ {
		if err := testDB.PingContext(ctx); err == nil {
			break
		}
		time.Sleep(time.Second)
	}

	// Apply schema migrations.
	for _, path := range []string{
		"../database/migrations/001_init.sql",
		"../database/migrations/002_indexes.sql",
	} {
		content, err := os.ReadFile(path)
		if err != nil {
			fmt.Printf("read migration %s: %v\n", path, err)
			os.Exit(1)
		}
		if _, err := testDB.ExecContext(ctx, string(content)); err != nil {
			fmt.Printf("apply migration %s: %v\n", path, err)
			os.Exit(1)
		}
	}

	os.Exit(m.Run())
}

// ── TestCreateAndGetTask ──────────────────────────────────────────────────────

func TestCreateAndGetTask(t *testing.T) {
	ctx := context.Background()

	user := testutil.CreateTestUser(t, testDB, "taskuser", testutil.UniqueEmail("taskuser"), "pass")
	team := testutil.CreateTestTeam(t, testDB, "TaskTeam", user.ID)

	taskRepo := repository.NewTaskRepository(testDB)

	task := &models.Task{
		Title:     "Integration task",
		Status:    "todo",
		Priority:  "medium",
		TeamID:    team.ID,
		CreatedBy: user.ID,
	}

	created, err := taskRepo.Create(ctx, task)
	require.NoError(t, err)
	assert.NotZero(t, created.ID)
	assert.Equal(t, "Integration task", created.Title)

	fetched, err := taskRepo.GetByID(ctx, created.ID)
	require.NoError(t, err)
	assert.Equal(t, created.ID, fetched.ID)
	assert.Equal(t, "todo", fetched.Status)
}

// ── TestListTasks_WithFilters ─────────────────────────────────────────────────

func TestListTasks_WithFilters(t *testing.T) {
	ctx := context.Background()

	user := testutil.CreateTestUser(t, testDB, "listuser", testutil.UniqueEmail("listuser"), "pass")
	team := testutil.CreateTestTeam(t, testDB, "ListTeam", user.ID)

	taskRepo := repository.NewTaskRepository(testDB)

	for i, status := range []string{"todo", "todo", "done"} {
		_, err := taskRepo.Create(ctx, &models.Task{
			Title:     fmt.Sprintf("Task %d", i+1),
			Status:    status,
			Priority:  "medium",
			TeamID:    team.ID,
			CreatedBy: user.ID,
		})
		require.NoError(t, err)
	}

	// All tasks in team.
	items, total, err := taskRepo.List(ctx, models.TaskFilter{TeamID: team.ID}, 1, 10)
	require.NoError(t, err)
	assert.Equal(t, 3, total)
	assert.Len(t, items, 3)

	// Only "todo" status.
	todoItems, todoTotal, err := taskRepo.List(ctx, models.TaskFilter{TeamID: team.ID, Status: "todo"}, 1, 10)
	require.NoError(t, err)
	assert.Equal(t, 2, todoTotal)
	assert.Len(t, todoItems, 2)
}

// ── TestTaskHistory ───────────────────────────────────────────────────────────

func TestTaskHistory(t *testing.T) {
	ctx := context.Background()

	user := testutil.CreateTestUser(t, testDB, "histuser", testutil.UniqueEmail("histuser"), "pass")
	team := testutil.CreateTestTeam(t, testDB, "HistTeam", user.ID)
	task := testutil.CreateTestTask(t, testDB, "Hist Task", team.ID, user.ID)

	taskRepo := repository.NewTaskRepository(testDB)

	entry := models.TaskHistory{
		TaskID:    task.ID,
		ChangedBy: user.ID,
		FieldName: "status",
		OldValue:  "todo",
		NewValue:  "in_progress",
	}
	require.NoError(t, taskRepo.AddHistoryEntry(ctx, entry))

	history, err := taskRepo.GetHistory(ctx, task.ID)
	require.NoError(t, err)
	require.Len(t, history, 1)
	assert.Equal(t, "status", history[0].FieldName)
	assert.Equal(t, "todo", history[0].OldValue)
	assert.Equal(t, "in_progress", history[0].NewValue)
}

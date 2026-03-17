-- Migration 001: initial schema

CREATE TABLE IF NOT EXISTS users (
    id            BIGINT UNSIGNED  AUTO_INCREMENT PRIMARY KEY,
    username      VARCHAR(50)      UNIQUE NOT NULL,
    email         VARCHAR(255)     UNIQUE NOT NULL,
    password_hash VARCHAR(255)     NOT NULL,
    created_at    TIMESTAMP        DEFAULT CURRENT_TIMESTAMP,
    updated_at    TIMESTAMP        DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE IF NOT EXISTS teams (
    id          BIGINT UNSIGNED  AUTO_INCREMENT PRIMARY KEY,
    name        VARCHAR(100)     NOT NULL,
    description TEXT,
    created_by  BIGINT UNSIGNED  NOT NULL,
    created_at  TIMESTAMP        DEFAULT CURRENT_TIMESTAMP,
    updated_at  TIMESTAMP        DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
    CONSTRAINT fk_teams_created_by FOREIGN KEY (created_by) REFERENCES users(id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE IF NOT EXISTS team_members (
    id         BIGINT UNSIGNED  AUTO_INCREMENT PRIMARY KEY,
    team_id    BIGINT UNSIGNED  NOT NULL,
    user_id    BIGINT UNSIGNED  NOT NULL,
    role       ENUM('owner','admin','member') NOT NULL DEFAULT 'member',
    joined_at  TIMESTAMP        DEFAULT CURRENT_TIMESTAMP,
    UNIQUE KEY uq_team_user (team_id, user_id),
    CONSTRAINT fk_team_members_team FOREIGN KEY (team_id) REFERENCES teams(id),
    CONSTRAINT fk_team_members_user FOREIGN KEY (user_id) REFERENCES users(id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE IF NOT EXISTS tasks (
    id          BIGINT UNSIGNED  AUTO_INCREMENT PRIMARY KEY,
    title       VARCHAR(255)     NOT NULL,
    description TEXT,
    status      ENUM('todo','in_progress','done','cancelled') NOT NULL DEFAULT 'todo',
    priority    ENUM('low','medium','high')                   NOT NULL DEFAULT 'medium',
    team_id     BIGINT UNSIGNED  NOT NULL,
    assignee_id BIGINT UNSIGNED,
    created_by  BIGINT UNSIGNED  NOT NULL,
    due_date    DATE,
    created_at  TIMESTAMP        DEFAULT CURRENT_TIMESTAMP,
    updated_at  TIMESTAMP        DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
    CONSTRAINT fk_tasks_team     FOREIGN KEY (team_id)     REFERENCES teams(id),
    CONSTRAINT fk_tasks_assignee FOREIGN KEY (assignee_id) REFERENCES users(id),
    CONSTRAINT fk_tasks_creator  FOREIGN KEY (created_by)  REFERENCES users(id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE IF NOT EXISTS task_history (
    id         BIGINT UNSIGNED  AUTO_INCREMENT PRIMARY KEY,
    task_id    BIGINT UNSIGNED  NOT NULL,
    changed_by BIGINT UNSIGNED  NOT NULL,
    field_name VARCHAR(50)      NOT NULL,
    old_value  TEXT,
    new_value  TEXT,
    changed_at TIMESTAMP        DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT fk_task_history_task    FOREIGN KEY (task_id)    REFERENCES tasks(id),
    CONSTRAINT fk_task_history_changer FOREIGN KEY (changed_by) REFERENCES users(id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE IF NOT EXISTS task_comments (
    id         BIGINT UNSIGNED  AUTO_INCREMENT PRIMARY KEY,
    task_id    BIGINT UNSIGNED  NOT NULL,
    user_id    BIGINT UNSIGNED  NOT NULL,
    content    TEXT             NOT NULL,
    created_at TIMESTAMP        DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMP        DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
    CONSTRAINT fk_task_comments_task FOREIGN KEY (task_id) REFERENCES tasks(id),
    CONSTRAINT fk_task_comments_user FOREIGN KEY (user_id) REFERENCES users(id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

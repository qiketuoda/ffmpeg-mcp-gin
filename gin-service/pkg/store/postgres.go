package store

import (
	"database/sql"
	"fmt"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib" // 注册 "pgx" 驱动，走 database/sql 接口
)

// PGStore PostgreSQL 事实源。用 pgx/v5 stdlib 适配 database/sql，与 SQLiteStore 代码对称。
// Serverless 上务必把 DSN 指向数据库代理 / PgBouncer(transaction 模式)，并限制 PGMaxConns。
type PGStore struct {
	db *sql.DB
}

// NewPGStore 构造 PG 事实源并建表。
func NewPGStore(dsn string, maxConns int32) (*PGStore, error) {
	if dsn == "" {
		return nil, fmt.Errorf("PG DSN 不能为空")
	}
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		return nil, fmt.Errorf("open pg: %w", err)
	}
	if maxConns <= 0 {
		maxConns = 5
	}
	db.SetMaxOpenConns(int(maxConns))
	db.SetMaxIdleConns(int(maxConns) / 2)
	db.SetConnMaxLifetime(30 * time.Minute)
	s := &PGStore{db: db}
	if err := s.migrate(); err != nil {
		db.Close()
		return nil, err
	}
	return s, nil
}

func (s *PGStore) migrate() error {
	const ddl = `
CREATE TABLE IF NOT EXISTS tasks (
  id           TEXT PRIMARY KEY,
  kind         TEXT NOT NULL,
  status       TEXT NOT NULL,
  progress     INTEGER NOT NULL DEFAULT 0,
  input_path   TEXT NOT NULL DEFAULT '',
  output_path  TEXT NOT NULL DEFAULT '',
  params_json  TEXT NOT NULL DEFAULT '{}',
  storage_ref  TEXT NOT NULL DEFAULT '',
  download_url TEXT NOT NULL DEFAULT '',
  error_msg    TEXT NOT NULL DEFAULT '',
  created_at   TIMESTAMPTZ NOT NULL,
  updated_at   TIMESTAMPTZ NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_tasks_status ON tasks(status);
CREATE INDEX IF NOT EXISTS idx_tasks_created ON tasks(created_at DESC);
`
	_, err := s.db.Exec(ddl)
	return err
}

// 时间列用 TIMESTAMPTZ，参数直接传 time.Time（pgx 原生支持），与 scanTask 的字符串解析不同。
const pgTaskCols = `id,kind,status,progress,input_path,output_path,params_json,storage_ref,download_url,error_msg,created_at,updated_at`

func (s *PGStore) Create(t *Task) error {
	_, err := s.db.Exec(
		`INSERT INTO tasks (`+pgTaskCols+`)
		 VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12)`,
		t.ID, t.Kind, t.Status, t.Progress, t.InputPath, t.OutputPath,
		t.ParamsJSON, t.StorageRef, t.DownloadURL, t.Error, t.CreatedAt, t.UpdatedAt)
	return err
}

func (s *PGStore) Update(t *Task) error {
	_, err := s.db.Exec(
		`UPDATE tasks SET status=$1, progress=$2, output_path=$3, storage_ref=$4, download_url=$5,
		 error_msg=$6, updated_at=$7 WHERE id=$8`,
		t.Status, t.Progress, t.OutputPath, t.StorageRef, t.DownloadURL, t.Error, time.Now().UTC(), t.ID)
	return err
}

func (s *PGStore) Get(id string) (*Task, error) {
	row := s.db.QueryRow(`SELECT `+pgTaskCols+` FROM tasks WHERE id=$1`, id)
	var t Task
	err := row.Scan(&t.ID, &t.Kind, &t.Status, &t.Progress, &t.InputPath,
		&t.OutputPath, &t.ParamsJSON, &t.StorageRef, &t.DownloadURL, &t.Error, &t.CreatedAt, &t.UpdatedAt)
	if err != nil {
		return nil, err
	}
	return &t, nil
}

func (s *PGStore) List(limit, offset int) ([]*Task, error) {
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	rows, err := s.db.Query(
		`SELECT `+pgTaskCols+` FROM tasks ORDER BY created_at DESC LIMIT $1 OFFSET $2`, limit, offset)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*Task
	for rows.Next() {
		var t Task
		if err := rows.Scan(&t.ID, &t.Kind, &t.Status, &t.Progress, &t.InputPath,
			&t.OutputPath, &t.ParamsJSON, &t.StorageRef, &t.DownloadURL, &t.Error, &t.CreatedAt, &t.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, &t)
	}
	return out, rows.Err()
}

func (s *PGStore) Delete(id string) error {
	_, err := s.db.Exec(`DELETE FROM tasks WHERE id=$1`, id)
	return err
}

func (s *PGStore) Close() error { return s.db.Close() }

package store

import (
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"time"

	_ "modernc.org/sqlite"
)

// SQLiteStore 基于标准库 database/sql + 社区纯 Go SQLite 驱动。
// 本地开发默认后端；Serverless 多实例不共享磁盘，云上应切 PG。
type SQLiteStore struct {
	db *sql.DB
}

// NewSQLiteStore 构造 SQLite 事实源。
func NewSQLiteStore(dbPath string) (*SQLiteStore, error) {
	if err := os.MkdirAll(filepath.Dir(dbPath), 0o755); err != nil {
		return nil, fmt.Errorf("create db dir: %w", err)
	}
	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		return nil, fmt.Errorf("open sqlite: %w", err)
	}
	// SQLite 单写者，限制单连接避免 database is locked。
	db.SetMaxOpenConns(1)
	s := &SQLiteStore{db: db}
	if err := s.migrate(); err != nil {
		db.Close()
		return nil, err
	}
	return s, nil
}

func (s *SQLiteStore) migrate() error {
	const ddl = `
CREATE TABLE IF NOT EXISTS tasks (
  id          TEXT PRIMARY KEY,
  kind        TEXT NOT NULL,
  status      TEXT NOT NULL,
  progress    INTEGER NOT NULL DEFAULT 0,
  input_path  TEXT NOT NULL DEFAULT '',
  output_path TEXT NOT NULL DEFAULT '',
  params_json  TEXT NOT NULL DEFAULT '{}',
  storage_ref  TEXT NOT NULL DEFAULT '',
  download_url TEXT NOT NULL DEFAULT '',
  error_msg    TEXT NOT NULL DEFAULT '',
  created_at   TEXT NOT NULL,
  updated_at   TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_tasks_status ON tasks(status);
`
	if _, err := s.db.Exec(ddl); err != nil {
		return err
	}
	cols, err := s.columns()
	if err != nil {
		return err
	}
	if !cols["storage_ref"] {
		_, _ = s.db.Exec(`ALTER TABLE tasks ADD COLUMN storage_ref TEXT NOT NULL DEFAULT ''`)
	}
	if !cols["download_url"] {
		_, _ = s.db.Exec(`ALTER TABLE tasks ADD COLUMN download_url TEXT NOT NULL DEFAULT ''`)
	}
	return nil
}

func (s *SQLiteStore) columns() (map[string]bool, error) {
	rows, err := s.db.Query(`PRAGMA table_info(tasks)`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	m := map[string]bool{}
	for rows.Next() {
		var cid, notnull, pk int
		var name, typ string
		var dflt interface{}
		if err := rows.Scan(&cid, &name, &typ, &notnull, &dflt, &pk); err != nil {
			return nil, err
		}
		m[name] = true
	}
	return m, rows.Err()
}

const taskCols = `id,kind,status,progress,input_path,output_path,params_json,storage_ref,download_url,error_msg,created_at,updated_at`

func (s *SQLiteStore) Create(t *Task) error {
	_, err := s.db.Exec(
		`INSERT INTO tasks (`+taskCols+`)
		 VALUES (?,?,?,?,?,?,?,?,?,?,?,?)`,
		t.ID, t.Kind, t.Status, t.Progress, t.InputPath, t.OutputPath,
		t.ParamsJSON, t.StorageRef, t.DownloadURL, t.Error, nowStr(t.CreatedAt), nowStr(t.UpdatedAt))
	return err
}

func (s *SQLiteStore) Update(t *Task) error {
	_, err := s.db.Exec(
		`UPDATE tasks SET status=?, progress=?, output_path=?, storage_ref=?, download_url=?, error_msg=?, updated_at=? WHERE id=?`,
		t.Status, t.Progress, t.OutputPath, t.StorageRef, t.DownloadURL, t.Error, nowStr(time.Now()), t.ID)
	return err
}

func (s *SQLiteStore) Get(id string) (*Task, error) {
	row := s.db.QueryRow(`SELECT `+taskCols+` FROM tasks WHERE id=?`, id)
	return scanTask(row)
}

func (s *SQLiteStore) List(limit, offset int) ([]*Task, error) {
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	rows, err := s.db.Query(
		`SELECT `+taskCols+` FROM tasks ORDER BY created_at DESC LIMIT ? OFFSET ?`, limit, offset)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*Task
	for rows.Next() {
		t, err := scanTask(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

func (s *SQLiteStore) Delete(id string) error {
	_, err := s.db.Exec(`DELETE FROM tasks WHERE id=?`, id)
	return err
}

func (s *SQLiteStore) Close() error { return s.db.Close() }

type scanner interface {
	Scan(dest ...interface{}) error
}

func scanTask(row scanner) (*Task, error) {
	var t Task
	var created, updated string
	err := row.Scan(&t.ID, &t.Kind, &t.Status, &t.Progress, &t.InputPath,
		&t.OutputPath, &t.ParamsJSON, &t.StorageRef, &t.DownloadURL, &t.Error, &created, &updated)
	if err != nil {
		return nil, err
	}
	t.CreatedAt, _ = time.Parse(time.RFC3339Nano, created)
	t.UpdatedAt, _ = time.Parse(time.RFC3339Nano, updated)
	return &t, nil
}

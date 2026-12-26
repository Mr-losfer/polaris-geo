package store

import (
	"database/sql"
	"errors"
)

// GetJob 查询任务。
func (s *Store) GetJob(id int64) (*Job, error) {
	j := &Job{}
	err := s.db.QueryRow(
		`SELECT id, type, status, progress, message, payload_json, created_at, finished_at FROM jobs WHERE id = ?`, id,
	).Scan(&j.ID, &j.Type, &j.Status, &j.Progress, &j.Message, &j.PayloadJSON, &j.CreatedAt, &j.FinishedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return j, nil
}

// CreateJob 创建任务。
func (s *Store) CreateJob(jobType, status, message, payloadJSON string) (int64, error) {
	if status == "" {
		status = "pending"
	}
	if payloadJSON == "" {
		payloadJSON = "{}"
	}
	res, err := s.db.Exec(
		`INSERT INTO jobs(type, status, progress, message, payload_json, created_at) VALUES(?, ?, 0, ?, ?, ?)`,
		jobType, status, message, payloadJSON, nowUnix(),
	)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

// UpdateJob 更新任务进度与消息。
func (s *Store) UpdateJob(id int64, status string, progress int, message string) error {
	_, err := s.db.Exec(`UPDATE jobs SET status = ?, progress = ?, message = ? WHERE id = ?`,
		status, progress, message, id)
	return err
}

// SetJobPayload 写入任务结果载荷（JSON 字符串）。
func (s *Store) SetJobPayload(id int64, payloadJSON string) error {
	if payloadJSON == "" {
		payloadJSON = "{}"
	}
	_, err := s.db.Exec(`UPDATE jobs SET payload_json = ? WHERE id = ?`, payloadJSON, id)
	return err
}

// FinishJob 结束任务（done/failed）。
func (s *Store) FinishJob(id int64, status, message string) error {
	if status == "done" {
		_, err := s.db.Exec(`UPDATE jobs SET status = ?, progress = 100, message = ?, finished_at = ? WHERE id = ?`,
			status, message, nowUnix(), id)
		return err
	}
	_, err := s.db.Exec(`UPDATE jobs SET status = ?, message = ?, finished_at = ? WHERE id = ?`,
		status, message, nowUnix(), id)
	return err
}

// LatestUpdateJob 返回最近一条 update 类型任务（供容器内更新助手定位任务）。
func (s *Store) LatestUpdateJob() (*Job, error) {
	j := &Job{}
	err := s.db.QueryRow(
		`SELECT id, type, status, progress, message, payload_json, created_at, finished_at
		 FROM jobs WHERE type = 'update' ORDER BY id DESC LIMIT 1`,
	).Scan(&j.ID, &j.Type, &j.Status, &j.Progress, &j.Message, &j.PayloadJSON, &j.CreatedAt, &j.FinishedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return j, nil
}

// AddUpdateHistory 新增更新历史记录并返回 ID。
func (s *Store) AddUpdateHistory(fromVersion, toVersion, mode, status, message string) (int64, error) {
	if status == "" {
		status = "running"
	}
	res, err := s.db.Exec(
		`INSERT INTO update_history(from_version, to_version, mode, status, message, created_at) VALUES(?, ?, ?, ?, ?, ?)`,
		fromVersion, toVersion, mode, status, message, nowUnix(),
	)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

// UpdateHistoryStatus 更新更新历史状态与消息。
func (s *Store) UpdateHistoryStatus(id int64, status, message string) error {
	_, err := s.db.Exec(`UPDATE update_history SET status = ?, message = ? WHERE id = ?`, status, message, id)
	return err
}

// GetUpdateHistory 按 ID 查询。
func (s *Store) GetUpdateHistory(id int64) (*UpdateHistory, error) {
	h := &UpdateHistory{}
	err := s.db.QueryRow(
		`SELECT id, from_version, to_version, mode, status, message, created_at FROM update_history WHERE id = ?`, id,
	).Scan(&h.ID, &h.FromVersion, &h.ToVersion, &h.Mode, &h.Status, &h.Message, &h.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return h, nil
}

// LatestUpdateHistory 返回最近一条更新历史（供更新助手使用）。
func (s *Store) LatestUpdateHistory() (*UpdateHistory, error) {
	h := &UpdateHistory{}
	err := s.db.QueryRow(
		`SELECT id, from_version, to_version, mode, status, message, created_at
		 FROM update_history ORDER BY id DESC LIMIT 1`,
	).Scan(&h.ID, &h.FromVersion, &h.ToVersion, &h.Mode, &h.Status, &h.Message, &h.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return h, nil
}

// ListUpdateHistory 返回最近的更新历史。
func (s *Store) ListUpdateHistory(limit int) ([]UpdateHistory, error) {
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	rows, err := s.db.Query(
		`SELECT id, from_version, to_version, mode, status, message, created_at
		 FROM update_history ORDER BY id DESC LIMIT ?`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]UpdateHistory, 0)
	for rows.Next() {
		var h UpdateHistory
		if err := rows.Scan(&h.ID, &h.FromVersion, &h.ToVersion, &h.Mode, &h.Status, &h.Message, &h.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, h)
	}
	return out, rows.Err()
}

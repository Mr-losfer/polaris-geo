package store

import (
	"database/sql"
	"errors"
)

// VerifyFile 对应 verify_files 表（搜索引擎站长验证文件）。
type VerifyFile struct {
	Name        string
	Content     []byte
	ContentType string
	Size        int
	CreatedAt   int64
	UpdatedAt   int64
}

// GetVerifyFile 按文件名读取验证文件，不存在返回 ErrNotFound。
func (s *Store) GetVerifyFile(name string) (*VerifyFile, error) {
	var f VerifyFile
	var content []byte
	err := s.db.QueryRow(
		`SELECT name, content, content_type, size, created_at, updated_at
		 FROM verify_files WHERE name = ?`, name,
	).Scan(&f.Name, &content, &f.ContentType, &f.Size, &f.CreatedAt, &f.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	f.Content = content
	return &f, nil
}

// ListVerifyFiles 按 name 升序返回全部验证文件。
func (s *Store) ListVerifyFiles() ([]*VerifyFile, error) {
	rows, err := s.db.Query(
		`SELECT name, content, content_type, size, created_at, updated_at
		 FROM verify_files ORDER BY name ASC`,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]*VerifyFile, 0)
	for rows.Next() {
		var f VerifyFile
		var content []byte
		if err := rows.Scan(&f.Name, &content, &f.ContentType, &f.Size, &f.CreatedAt, &f.UpdatedAt); err != nil {
			return nil, err
		}
		f.Content = content
		out = append(out, &f)
	}
	return out, rows.Err()
}

// UpsertVerifyFile 新建或覆盖验证文件，返回是否为新建。
func (s *Store) UpsertVerifyFile(name string, content []byte, contentType string) (bool, error) {
	now := nowUnix()
	res, err := s.db.Exec(
		`INSERT OR IGNORE INTO verify_files(name, content, content_type, size, created_at, updated_at)
		 VALUES(?, ?, ?, ?, ?, ?)`,
		name, content, contentType, len(content), now, now,
	)
	if err != nil {
		return false, err
	}
	if n, err := res.RowsAffected(); err == nil && n > 0 {
		return true, nil
	}
	if _, err := s.db.Exec(
		`UPDATE verify_files SET content = ?, content_type = ?, size = ?, updated_at = ?
		 WHERE name = ?`,
		content, contentType, len(content), now, name,
	); err != nil {
		return false, err
	}
	return false, nil
}

// DeleteVerifyFile 删除验证文件，返回是否实际删除。
func (s *Store) DeleteVerifyFile(name string) (bool, error) {
	res, err := s.db.Exec(`DELETE FROM verify_files WHERE name = ?`, name)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return false, err
	}
	return n > 0, nil
}

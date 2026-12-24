package store

import (
	"database/sql"
	"errors"
)

// CountUsers 返回用户数量。
func (s *Store) CountUsers() (int64, error) {
	var n int64
	err := s.db.QueryRow(`SELECT COUNT(*) FROM users`).Scan(&n)
	return n, err
}

// CreateUser 创建用户并返回 ID。
func (s *Store) CreateUser(username, passwordHash, role string) (int64, error) {
	if role == "" {
		role = "admin"
	}
	res, err := s.db.Exec(
		`INSERT INTO users(username, password_hash, role, created_at) VALUES(?, ?, ?, ?)`,
		username, passwordHash, role, nowUnix(),
	)
	if err != nil {
		if isUniqueErr(err) {
			return 0, ErrConflict
		}
		return 0, err
	}
	return res.LastInsertId()
}

// GetUserByUsername 按用户名查询用户。
func (s *Store) GetUserByUsername(username string) (*User, error) {
	u := &User{}
	err := s.db.QueryRow(
		`SELECT id, username, password_hash, role, created_at, last_login_at FROM users WHERE username = ?`,
		username,
	).Scan(&u.ID, &u.Username, &u.PasswordHash, &u.Role, &u.CreatedAt, &u.LastLoginAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return u, nil
}

// GetUserByID 按 ID 查询用户。
func (s *Store) GetUserByID(id int64) (*User, error) {
	u := &User{}
	err := s.db.QueryRow(
		`SELECT id, username, password_hash, role, created_at, last_login_at FROM users WHERE id = ?`, id,
	).Scan(&u.ID, &u.Username, &u.PasswordHash, &u.Role, &u.CreatedAt, &u.LastLoginAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return u, nil
}

// UpdateUserPassword 更新密码哈希。
func (s *Store) UpdateUserPassword(id int64, hash string) error {
	_, err := s.db.Exec(`UPDATE users SET password_hash = ? WHERE id = ?`, hash, id)
	return err
}

// TouchLastLogin 更新最近登录时间。
func (s *Store) TouchLastLogin(id int64) error {
	_, err := s.db.Exec(`UPDATE users SET last_login_at = ? WHERE id = ?`, nowUnix(), id)
	return err
}

// InsertAuditLog 写入审计日志（尽力而为）。
func (s *Store) InsertAuditLog(userID int64, action, detail, ip string) error {
	_, err := s.db.Exec(
		`INSERT INTO audit_logs(user_id, action, detail, ip, created_at) VALUES(?, ?, ?, ?, ?)`,
		userID, action, detail, ip, nowUnix(),
	)
	return err
}

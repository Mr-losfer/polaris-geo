package store

import (
	"database/sql"
	"errors"
	"strconv"
	"strings"
)

// GetSetting 读取设置项，第二个返回值表示是否存在。
func (s *Store) GetSetting(key string) (string, bool, error) {
	var value string
	err := s.db.QueryRow(`SELECT value FROM settings WHERE key = ?`, key).Scan(&value)
	if errors.Is(err, sql.ErrNoRows) {
		return "", false, nil
	}
	if err != nil {
		return "", false, err
	}
	return value, true, nil
}

// SetSetting 写入（或更新）设置项。
func (s *Store) SetSetting(key, value string) error {
	_, err := s.db.Exec(
		`INSERT INTO settings(key, value, updated_at) VALUES(?, ?, ?)
		 ON CONFLICT(key) DO UPDATE SET value = excluded.value, updated_at = excluded.updated_at`,
		key, value, nowUnix(),
	)
	return err
}

// SetSettings 在一个事务中写入多个设置项。
func (s *Store) SetSettings(values map[string]string) error {
	if len(values) == 0 {
		return nil
	}
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	now := nowUnix()
	stmt, err := tx.Prepare(
		`INSERT INTO settings(key, value, updated_at) VALUES(?, ?, ?)
		 ON CONFLICT(key) DO UPDATE SET value = excluded.value, updated_at = excluded.updated_at`,
	)
	if err != nil {
		return err
	}
	defer stmt.Close()
	for k, v := range values {
		if _, err := stmt.Exec(k, v, now); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// EnsureDefaults 仅写入缺失的默认设置，不覆盖已有值。
func (s *Store) EnsureDefaults(defaults map[string]string) error {
	if len(defaults) == 0 {
		return nil
	}
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	now := nowUnix()
	stmt, err := tx.Prepare(`INSERT OR IGNORE INTO settings(key, value, updated_at) VALUES(?, ?, ?)`)
	if err != nil {
		return err
	}
	defer stmt.Close()
	for k, v := range defaults {
		if _, err := stmt.Exec(k, v, now); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// GetAllSettings 返回全部设置键值。
func (s *Store) GetAllSettings() (map[string]string, error) {
	rows, err := s.db.Query(`SELECT key, value FROM settings`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make(map[string]string)
	for rows.Next() {
		var k, v string
		if err := rows.Scan(&k, &v); err != nil {
			return nil, err
		}
		out[k] = v
	}
	return out, rows.Err()
}

// StringSetting 读取字符串设置，缺失时返回默认值。
func (s *Store) StringSetting(key, def string) string {
	v, ok, err := s.GetSetting(key)
	if err != nil || !ok {
		return def
	}
	return v
}

// BoolSetting 读取布尔设置（true/1/yes/on 为真）。
func (s *Store) BoolSetting(key string, def bool) bool {
	v, ok, err := s.GetSetting(key)
	if err != nil || !ok {
		return def
	}
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "true", "1", "yes", "on":
		return true
	case "false", "0", "no", "off":
		return false
	}
	return def
}

// FloatSetting 读取浮点数设置，解析失败时返回默认值。
func (s *Store) FloatSetting(key string, def float64) float64 {
	v, ok, err := s.GetSetting(key)
	if err != nil || !ok {
		return def
	}
	f, err := strconv.ParseFloat(strings.TrimSpace(v), 64)
	if err != nil {
		return def
	}
	return f
}

// IntSetting 读取整数设置，解析失败时返回默认值。
func (s *Store) IntSetting(key string, def int) int {
	v, ok, err := s.GetSetting(key)
	if err != nil || !ok {
		return def
	}
	n, err := strconv.Atoi(strings.TrimSpace(v))
	if err != nil {
		return def
	}
	return n
}

// EncryptedSetting 读取并解密敏感设置（如 ai.api_key），失败返回空字符串。
func (s *Store) EncryptedSetting(key string) string {
	v, ok, err := s.GetSetting(key)
	if err != nil || !ok || v == "" {
		return ""
	}
	plain, err := s.Decrypt(v)
	if err != nil {
		return ""
	}
	return plain
}

// SetEncryptedSetting 加密并写入敏感设置；空字符串直接清空。
func (s *Store) SetEncryptedSetting(key, plain string) error {
	if strings.TrimSpace(plain) == "" {
		return s.SetSetting(key, "")
	}
	enc, err := s.Encrypt(plain)
	if err != nil {
		return err
	}
	return s.SetSetting(key, enc)
}

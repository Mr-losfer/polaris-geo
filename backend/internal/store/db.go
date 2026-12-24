// Package store 封装 SQLite 访问：打开数据库、执行迁移、提供各表 DAO 与设置加解密。
package store

import (
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	_ "modernc.org/sqlite"
)

// Store 是数据库访问入口。所有写操作通过单连接串行化，避免 SQLITE_BUSY。
type Store struct {
	db   *sql.DB
	path string
	key  []byte // AES-256-GCM 主密钥（由 secret 派生）
}

// Open 打开（必要时创建）SQLite 数据库并执行幂等迁移。
func Open(path string) (*Store, error) {
	if strings.TrimSpace(path) == "" {
		path = "./data/polaris.db"
	}
	if path != ":memory:" && !strings.HasPrefix(path, "file:") {
		if dir := filepath.Dir(path); dir != "" && dir != "." {
			if err := os.MkdirAll(dir, 0o755); err != nil {
				return nil, fmt.Errorf("创建数据目录失败: %w", err)
			}
		}
	}
	dsn := buildDSN(path)
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, fmt.Errorf("打开数据库失败: %w", err)
	}
	// 单连接：写操作天然串行，配合 busy_timeout 避免并发写冲突。
	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(1)
	db.SetConnMaxLifetime(0)
	if err := db.Ping(); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("连接数据库失败: %w", err)
	}
	st := &Store{db: db, path: path}
	if err := st.migrate(); err != nil {
		_ = db.Close()
		return nil, err
	}
	return st, nil
}

var memDBCounter uint64

func buildDSN(path string) string {
	const params = "_pragma=busy_timeout(10000)&_pragma=journal_mode(WAL)&_pragma=foreign_keys(1)&_pragma=synchronous(NORMAL)"
	if path == ":memory:" {
		n := atomic.AddUint64(&memDBCounter, 1)
		return "file:polaris-mem-" + strconv.FormatUint(n, 10) + "?mode=memory&cache=shared&" + params
	}
	if strings.HasPrefix(path, "file:") {
		if strings.Contains(path, "?") {
			return path + "&" + params
		}
		return path + "?" + params
	}
	// 转义 URI 中的特殊字符，避免 DSN 被截断
	safe := strings.ReplaceAll(path, "?", "%3F")
	safe = strings.ReplaceAll(safe, "#", "%23")
	return "file:" + safe + "?" + params
}

// Close 关闭数据库连接。
func (s *Store) Close() error {
	if s == nil || s.db == nil {
		return nil
	}
	return s.db.Close()
}

// DB 暴露底层连接（供统计等复杂查询使用）。
func (s *Store) DB() *sql.DB { return s.db }

// Path 返回数据库文件路径。
func (s *Store) Path() string { return s.path }

// DBSizeBytes 返回数据库文件（含 WAL/SHM）占用字节数。
func (s *Store) DBSizeBytes() int64 {
	if s == nil || s.path == ":memory:" || strings.HasPrefix(s.path, "file:") {
		return 0
	}
	var total int64
	for _, p := range []string{s.path, s.path + "-wal", s.path + "-shm"} {
		if fi, err := os.Stat(p); err == nil && fi.Mode().IsRegular() {
			total += fi.Size()
		}
	}
	return total
}

// now 返回当前 Unix 秒。
func nowUnix() int64 { return time.Now().Unix() }

// isUniqueErr 判断是否为 SQLite 唯一约束错误。
func isUniqueErr(err error) bool {
	if err == nil {
		return false
	}
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "unique constraint") || strings.Contains(msg, "constraint failed: unique")
}

// ErrNotFound 表示记录不存在。
var ErrNotFound = errors.New("not found")

// ErrConflict 表示唯一约束冲突。
var ErrConflict = errors.New("conflict")

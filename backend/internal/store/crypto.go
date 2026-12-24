package store

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
)

const encPrefix = "enc:"

// SetSecret 设置主密钥（SHA-256 派生 32 字节 AES-256 密钥）。
func (s *Store) SetSecret(secret string) {
	sum := sha256.Sum256([]byte(secret))
	s.key = append([]byte(nil), sum[:]...)
}

// EnsureSecret 解析实际生效的 secret：优先环境变量，其次 settings 中的 auth.secret，
// 都没有则随机生成 32 字节 hex 并持久化。返回生效的 secret 并初始化加密密钥。
func (s *Store) EnsureSecret(envSecret string) (string, error) {
	secret := strings.TrimSpace(envSecret)
	if secret == "" {
		v, ok, err := s.GetSetting("auth.secret")
		if err != nil {
			return "", err
		}
		if ok && strings.TrimSpace(v) != "" {
			secret = v
		}
	}
	if secret == "" {
		buf := make([]byte, 32)
		if _, err := rand.Read(buf); err != nil {
			return "", fmt.Errorf("生成密钥失败: %w", err)
		}
		secret = hex.EncodeToString(buf)
		if err := s.SetSetting("auth.secret", secret); err != nil {
			return "", fmt.Errorf("保存密钥失败: %w", err)
		}
	}
	s.SetSecret(secret)
	return secret, nil
}

// Encrypt 将明文加密为 "enc:" 前缀的 Base64 字符串（AES-256-GCM）。
func (s *Store) Encrypt(plain string) (string, error) {
	if plain == "" {
		return "", nil
	}
	if len(s.key) == 0 {
		return "", errors.New("加密密钥尚未初始化")
	}
	block, err := aes.NewCipher(s.key)
	if err != nil {
		return "", err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return "", err
	}
	sealed := gcm.Seal(nonce, nonce, []byte(plain), nil)
	return encPrefix + base64.StdEncoding.EncodeToString(sealed), nil
}

// Decrypt 解密 Encrypt 产出的字符串；非 enc: 前缀的历史明文原样返回。
func (s *Store) Decrypt(stored string) (string, error) {
	if stored == "" {
		return "", nil
	}
	if !strings.HasPrefix(stored, encPrefix) {
		return stored, nil
	}
	if len(s.key) == 0 {
		return "", errors.New("加密密钥尚未初始化")
	}
	raw, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(stored, encPrefix))
	if err != nil {
		return "", fmt.Errorf("解密数据损坏: %w", err)
	}
	block, err := aes.NewCipher(s.key)
	if err != nil {
		return "", err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}
	ns := gcm.NonceSize()
	if len(raw) < ns {
		return "", errors.New("密文长度不足")
	}
	plain, err := gcm.Open(nil, raw[:ns], raw[ns:], nil)
	if err != nil {
		return "", fmt.Errorf("解密失败（POLARIS_SECRET 可能已变更）: %w", err)
	}
	return string(plain), nil
}

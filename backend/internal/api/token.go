package api

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"strings"
	"time"
)

type tokenPayload struct {
	UID      int64  `json:"uid"`
	Username string `json:"username"`
	Exp      int64  `json:"exp"`
	Iat      int64  `json:"iat"`
}

const tokenTTL = 7 * 24 * time.Hour

func signToken(secret string, uid int64, username string, now time.Time) string {
	payload := tokenPayload{
		UID:      uid,
		Username: username,
		Exp:      now.Add(tokenTTL).Unix(),
		Iat:      now.Unix(),
	}
	raw, _ := json.Marshal(payload)
	body := base64.RawURLEncoding.EncodeToString(raw)
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(body))
	sig := base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
	return body + "." + sig
}

func verifyToken(secret, token string, now time.Time) (*tokenPayload, error) {
	token = strings.TrimSpace(token)
	parts := strings.Split(token, ".")
	if len(parts) != 2 {
		return nil, errors.New("令牌格式错误")
	}
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(parts[0]))
	expected := mac.Sum(nil)
	got, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil || !hmac.Equal(expected, got) {
		return nil, errors.New("令牌签名无效")
	}
	raw, err := base64.RawURLEncoding.DecodeString(parts[0])
	if err != nil {
		return nil, errors.New("令牌解码失败")
	}
	var p tokenPayload
	if err := json.Unmarshal(raw, &p); err != nil {
		return nil, errors.New("令牌内容无效")
	}
	if p.UID <= 0 || p.Exp <= now.Unix() {
		return nil, errors.New("令牌已过期")
	}
	return &p, nil
}

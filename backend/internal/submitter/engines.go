package submitter

import (
	"bytes"
	"context"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const (
	bingAuthGuide  = "Bing Webmaster API Key 无效或无权限：请在 Bing Webmaster Tools → Settings → API access 重新生成 API key，并确认站点已验证；也可改用免配置的 IndexNow。"
	baiduAuthGuide = "百度 token 与站点不匹配：请确认该 token 属于已验证站点，且「站点与品牌」中的站点 URL 与百度搜索资源平台验证的站点一致。"
)

// bingAuthFailure 判断 Bing 响应是否属于 API Key 无效/无权限（HTTP 401/403 或响应体错误码）。
func bingAuthFailure(status int, respBody string) bool {
	if status == http.StatusUnauthorized || status == http.StatusForbidden {
		return true
	}
	if strings.Contains(strings.ToLower(respBody), "notauthorized") {
		return true
	}
	compact := strings.NewReplacer(" ", "", "\t", "", "\r", "", "\n", "").Replace(respBody)
	return strings.Contains(compact, `"ErrorCode":14`) || strings.Contains(compact, `"ErrorCode":"14"`)
}

func doRequest(ctx context.Context, cfg EngineConfig, req *http.Request) (int, string, error) {
	resp, err := cfg.client().Do(req.WithContext(ctx))
	if err != nil {
		return 0, "", err
	}
	return resp.StatusCode, readBody(resp.Body), nil
}

func requireSiteURL(cfg EngineConfig) (string, error) {
	base := baseSiteURL(cfg.SiteURL)
	if !validHTTPURL(base) {
		return "", errors.New("请先在站点设置中配置有效的 site_url（http/https）")
	}
	return base, nil
}

func newRequest(ctx context.Context, method, endpoint string, body []byte) (*http.Request, error) {
	req, err := http.NewRequestWithContext(ctx, method, endpoint, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	return req, nil
}

// ---------------------------------------------------------------------------
// 1. IndexNow（免配置；一次提交覆盖 Bing / Yandex / Naver / Seznam 等成员）
// ---------------------------------------------------------------------------

type indexNowEngine struct{}

func (indexNowEngine) ID() string { return EngineIndexNow }

func (indexNowEngine) Submit(ctx context.Context, cfg EngineConfig, urls []string) (Result, error) {
	base, err := requireSiteURL(cfg)
	if err != nil {
		return Result{}, err
	}
	key := strings.TrimSpace(cfg.IndexNowKey)
	if key == "" {
		return Result{}, errors.New("IndexNow key 尚未生成，请重新保存提交设置")
	}
	host := siteHost(base)
	endpoint := strings.TrimSpace(cfg.IndexNowEndpoint)
	if endpoint == "" {
		endpoint = DefaultIndexNowEndpoint
	}
	u, err := url.Parse(endpoint)
	if err != nil || !validHTTPURL(endpoint) {
		return Result{}, errors.New("IndexNow endpoint 无效")
	}
	if u.Path == "" || u.Path == "/" {
		u.Path = "/indexnow"
	}
	payload := struct {
		Host        string   `json:"host"`
		Key         string   `json:"key"`
		KeyLocation string   `json:"keyLocation"`
		URLList     []string `json:"urlList"`
	}{
		Host:        host,
		Key:         key,
		KeyLocation: base + "/indexnow.txt",
		URLList:     urls,
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return Result{}, err
	}
	req, err := newRequest(ctx, http.MethodPost, u.String(), body)
	if err != nil {
		return Result{}, err
	}
	req.Header.Set("Content-Type", "application/json")
	status, respBody, err := doRequest(ctx, cfg, req)
	if err != nil {
		return Result{}, fmt.Errorf("IndexNow 提交失败：%s", sanitizeText(err.Error(), cfg, maxErrorBodyRunes))
	}
	respJSON := sanitizeText(respBody, cfg, maxResponseRunes)
	if status != http.StatusOK && status != http.StatusAccepted {
		msg, _ := sanitizedError(cfg, status, respBody, "IndexNow 拒绝本次提交")
		return Result{HTTPStatus: status, Message: msg, ResponseJSON: respJSON}, errors.New(msg)
	}
	return Result{
		HTTPStatus:     status,
		SubmittedCount: len(urls),
		Message:        fmt.Sprintf("已通知 IndexNow，共 %d 条（HTTP %d）", len(urls), status),
		ResponseJSON:   respJSON,
	}, nil
}

// ---------------------------------------------------------------------------
// 2. 百度普通收录 API（text/plain，每行一个 URL）
// ---------------------------------------------------------------------------

// normalizeBaiduEndpoint forces the official Baidu endpoint to plain HTTP.
// Baidu serves data.zz.baidu.com behind shifen hosts whose TLS certificate only
// covers *.baidu.com (one level), so verifying https://data.zz.baidu.com always
// fails with x509 hostname mismatch. The official API itself is plain HTTP.
func normalizeBaiduEndpoint(endpoint string) string {
	u, err := url.Parse(endpoint)
	if err != nil {
		return endpoint
	}
	host := strings.ToLower(u.Hostname())
	if host == "data.zz.baidu.com" || strings.HasSuffix(host, ".zz.baidu.com") {
		u.Scheme = "http"
	}
	return u.String()
}

type baiduAPIEngine struct{}

func (baiduAPIEngine) ID() string { return EngineBaiduAPI }

func (baiduAPIEngine) Submit(ctx context.Context, cfg EngineConfig, urls []string) (Result, error) {
	base, err := requireSiteURL(cfg)
	if err != nil {
		return Result{}, err
	}
	token := strings.TrimSpace(cfg.BaiduToken)
	if token == "" {
		return Result{}, errors.New("百度普通收录 API 未配置 token")
	}
	endpoint := strings.TrimSpace(cfg.BaiduEndpoint)
	if endpoint == "" {
		endpoint = DefaultBaiduEndpoint
	}
	endpoint = normalizeBaiduEndpoint(endpoint)
	u, err := url.Parse(endpoint)
	if err != nil || !validHTTPURL(endpoint) {
		return Result{}, errors.New("百度收录 API endpoint 无效")
	}
	// Baidu does NOT URL-decode query params: site=https%3A%2F%2F... is rejected
	// with "site init fail". Keep site raw and only allow URL-safe tokens.
	if strings.ContainsAny(base, "?&# \t\r\n") {
		return Result{}, errors.New("站点 URL 含非法字符，无法提交到百度")
	}
	for i := 0; i < len(token); i++ {
		c := token[i]
		if !((c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || c == '-' || c == '_' || c == '.') {
			return Result{}, errors.New("百度 token 含非法字符，请检查是否复制完整")
		}
	}
	raw := u.RawQuery
	if raw != "" {
		raw += "&"
	}
	raw += "site=" + base + "&token=" + token
	u.RawQuery = raw

	req, err := newRequest(ctx, http.MethodPost, u.String(), []byte(strings.Join(urls, "\n")))
	if err != nil {
		return Result{}, err
	}
	req.Header.Set("Content-Type", "text/plain; charset=utf-8")
	status, respBody, err := doRequest(ctx, cfg, req)
	if err != nil {
		msg := sanitizeText(err.Error(), cfg, maxErrorBodyRunes)
		if strings.Contains(msg, "x509:") {
			msg += "（证书校验失败：百度官方接口请使用 http://data.zz.baidu.com/urls）"
		}
		return Result{}, fmt.Errorf("百度收录 API 提交失败：%s", msg)
	}
	respJSON := sanitizeText(respBody, cfg, maxResponseRunes)
	var parsed struct {
		Success     int             `json:"success"`
		Remain      int             `json:"remain"`
		Error       json.RawMessage `json:"error"`
		Message     string          `json:"message"`
		NotSameSite []string        `json:"not_same_site"`
		NotValid    []string        `json:"not_valid"`
	}
	_ = json.Unmarshal([]byte(respBody), &parsed)
	upstreamMsg := sanitizeText(parsed.Message, cfg, maxErrorBodyRunes)
	hasError := false
	if len(parsed.Error) > 0 {
		e := strings.Trim(strings.TrimSpace(string(parsed.Error)), `"`)
		hasError = e != "" && e != "0" && e != "null"
	}

	if status < 200 || status >= 300 {
		if status == http.StatusUnauthorized {
			return Result{HTTPStatus: status, Message: baiduAuthGuide, ResponseJSON: respJSON}, errors.New(baiduAuthGuide)
		}
		fallback := "百度收录 API 提交失败"
		if upstreamMsg != "" {
			fallback += "：" + upstreamMsg
		}
		msg, _ := sanitizedError(cfg, status, respBody, fallback)
		return Result{HTTPStatus: status, Message: msg, ResponseJSON: respJSON}, errors.New(msg)
	}
	if hasError || parsed.Success <= 0 {
		msg := "百度收录 API 未接收本次提交"
		if upstreamMsg != "" {
			msg += "：" + upstreamMsg
		}
		return Result{HTTPStatus: status, Message: msg, ResponseJSON: respJSON}, errors.New(msg)
	}
	rejected := make(map[string]string)
	allowed := make(map[string]bool, len(urls))
	for _, u := range urls {
		allowed[u] = true
	}
	for _, u := range parsed.NotSameSite {
		if allowed[u] {
			rejected[u] = "not_same_site"
		}
	}
	for _, u := range parsed.NotValid {
		if allowed[u] {
			rejected[u] = "not_valid"
		}
	}
	msg := fmt.Sprintf("百度收录 API 已接收 %d 条，剩余配额 %d", parsed.Success, parsed.Remain)
	if upstreamMsg != "" {
		msg += "（" + upstreamMsg + "）"
	}
	if len(rejected) > 0 {
		msg += fmt.Sprintf("，拒绝 %d 条", len(rejected))
	}
	return Result{
		HTTPStatus:     status,
		SubmittedCount: parsed.Success,
		Message:        msg,
		ResponseJSON:   respJSON,
		Rejected:       rejected,
	}, nil
}

// ---------------------------------------------------------------------------
// 3. Bing URL Submission API
// ---------------------------------------------------------------------------

type bingAPIEngine struct{}

func (bingAPIEngine) ID() string { return EngineBingAPI }

func (bingAPIEngine) Submit(ctx context.Context, cfg EngineConfig, urls []string) (Result, error) {
	base, err := requireSiteURL(cfg)
	if err != nil {
		return Result{}, err
	}
	key := strings.TrimSpace(cfg.BingAPIKey)
	if key == "" {
		return Result{}, errors.New("Bing URL Submission API 未配置 api_key")
	}
	endpoint := strings.TrimSpace(cfg.BingEndpoint)
	if endpoint == "" {
		endpoint = DefaultBingEndpoint
	}
	u, err := url.Parse(endpoint)
	if err != nil || !validHTTPURL(endpoint) {
		return Result{}, errors.New("Bing API endpoint 无效")
	}
	q := u.Query()
	q.Set("apikey", key)
	u.RawQuery = q.Encode()

	body, err := json.Marshal(struct {
		SiteURL string   `json:"siteUrl"`
		URLList []string `json:"urlList"`
	}{SiteURL: base, URLList: urls})
	if err != nil {
		return Result{}, err
	}
	req, err := newRequest(ctx, http.MethodPost, u.String(), body)
	if err != nil {
		return Result{}, err
	}
	req.Header.Set("Content-Type", "application/json")
	status, respBody, err := doRequest(ctx, cfg, req)
	if err != nil {
		return Result{}, fmt.Errorf("Bing API 提交失败：%s", sanitizeText(err.Error(), cfg, maxErrorBodyRunes))
	}
	respJSON := sanitizeText(respBody, cfg, maxResponseRunes)
	if bingAuthFailure(status, respBody) {
		return Result{HTTPStatus: status, Message: bingAuthGuide, ResponseJSON: respJSON}, errors.New(bingAuthGuide)
	}
	if status == http.StatusTooManyRequests {
		msg := "Bing 提交频率超限（429），请稍后重试"
		return Result{HTTPStatus: status, Message: msg, ResponseJSON: respJSON}, errors.New(msg)
	}
	if status != http.StatusOK {
		msg, _ := sanitizedError(cfg, status, respBody, "Bing API 提交失败")
		return Result{HTTPStatus: status, Message: msg, ResponseJSON: respJSON}, errors.New(msg)
	}
	var parsed map[string]json.RawMessage
	if err := json.Unmarshal([]byte(respBody), &parsed); err != nil {
		msg := "Bing API 返回格式异常，请确认 api_key 与站点归属"
		return Result{HTTPStatus: status, Message: msg, ResponseJSON: respJSON}, errors.New(msg)
	}
	if _, ok := parsed["d"]; !ok {
		msg := "Bing API 未返回成功标记（期望 {\"d\":null}）"
		return Result{HTTPStatus: status, Message: msg, ResponseJSON: respJSON}, errors.New(msg)
	}
	return Result{
		HTTPStatus:     status,
		SubmittedCount: len(urls),
		Message:        fmt.Sprintf("已通知 Bing URL Submission API，共 %d 条", len(urls)),
		ResponseJSON:   respJSON,
	}, nil
}

// ---------------------------------------------------------------------------
// 4. Google Indexing API（自实现 OAuth2 JWT RS256，不引入第三方 Google SDK）
//
// 官方限制：Indexing API 主要面向 JobPosting / BroadcastEvent 等限时内容，
// 普通网页建议使用 sitemap.xml 与 Search Console；此处仅按用户配置执行通知。
// ---------------------------------------------------------------------------

type googleIndexingEngine struct{}

func (googleIndexingEngine) ID() string { return EngineGoogleIndexing }

type serviceAccount struct {
	ClientEmail string `json:"client_email"`
	PrivateKey  string `json:"private_key"`
	TokenURI    string `json:"token_uri"`
}

func parseServiceAccount(raw string) (*serviceAccount, *rsa.PrivateKey, error) {
	var sa serviceAccount
	if err := json.Unmarshal([]byte(raw), &sa); err != nil {
		return nil, nil, fmt.Errorf("Google Service Account JSON 格式无效")
	}
	if strings.TrimSpace(sa.ClientEmail) == "" || strings.TrimSpace(sa.PrivateKey) == "" {
		return nil, nil, fmt.Errorf("Google Service Account 缺少 client_email 或 private_key")
	}
	block, _ := pem.Decode([]byte(sa.PrivateKey))
	if block == nil {
		return nil, nil, fmt.Errorf("Google Service Account 私钥 PEM 解析失败")
	}
	var priv *rsa.PrivateKey
	if k, err := x509.ParsePKCS1PrivateKey(block.Bytes); err == nil {
		priv = k
	} else if k8, err8 := x509.ParsePKCS8PrivateKey(block.Bytes); err8 == nil {
		var ok bool
		priv, ok = k8.(*rsa.PrivateKey)
		if !ok {
			return nil, nil, fmt.Errorf("Google Service Account 私钥必须为 RSA 密钥")
		}
	} else {
		return nil, nil, fmt.Errorf("Google Service Account 私钥解析失败")
	}
	return &sa, priv, nil
}

// buildGoogleJWT 使用 RS256 签发 OAuth2 JWT bearer assertion。
func buildGoogleJWT(sa *serviceAccount, priv *rsa.PrivateKey, tokenURI string, now time.Time) (string, error) {
	header := `{"alg":"RS256","typ":"JWT"}`
	claims := struct {
		Iss   string `json:"iss"`
		Scope string `json:"scope"`
		Aud   string `json:"aud"`
		Iat   int64  `json:"iat"`
		Exp   int64  `json:"exp"`
	}{
		Iss:   sa.ClientEmail,
		Scope: GoogleIndexingScope,
		Aud:   tokenURI,
		Iat:   now.Unix(),
		Exp:   now.Add(time.Hour).Unix(),
	}
	claimsJSON, err := json.Marshal(claims)
	if err != nil {
		return "", err
	}
	enc := base64.RawURLEncoding
	signingInput := enc.EncodeToString([]byte(header)) + "." + enc.EncodeToString(claimsJSON)
	digest := sha256.Sum256([]byte(signingInput))
	sig, err := rsa.SignPKCS1v15(rand.Reader, priv, crypto.SHA256, digest[:])
	if err != nil {
		return "", err
	}
	return signingInput + "." + enc.EncodeToString(sig), nil
}

func googleAccessToken(ctx context.Context, cfg EngineConfig, sa *serviceAccount, priv *rsa.PrivateKey) (string, error) {
	tokenURI := strings.TrimSpace(cfg.GoogleTokenURI)
	if tokenURI == "" {
		tokenURI = strings.TrimSpace(sa.TokenURI)
	}
	if tokenURI == "" {
		tokenURI = DefaultGoogleTokenURI
	}
	if !validHTTPURL(tokenURI) {
		return "", errors.New("Google token_uri 无效")
	}
	jwt, err := buildGoogleJWT(sa, priv, tokenURI, time.Now())
	if err != nil {
		return "", fmt.Errorf("签发 Google OAuth2 JWT 失败：%s", sanitizeText(err.Error(), cfg, maxErrorBodyRunes))
	}
	form := url.Values{}
	form.Set("grant_type", "urn:ietf:params:oauth:grant-type:jwt-bearer")
	form.Set("assertion", jwt)
	req, err := newRequest(ctx, http.MethodPost, tokenURI, []byte(form.Encode()))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	status, body, err := doRequest(ctx, cfg, req)
	if err != nil {
		return "", fmt.Errorf("获取 Google access_token 失败：%s", sanitizeText(err.Error(), cfg, maxErrorBodyRunes))
	}
	var parsed struct {
		AccessToken      string `json:"access_token"`
		Error            string `json:"error"`
		ErrorDescription string `json:"error_description"`
	}
	_ = json.Unmarshal([]byte(body), &parsed)
	if status < 200 || status >= 300 || parsed.AccessToken == "" {
		desc := sanitizeText(parsed.ErrorDescription, cfg, maxErrorBodyRunes)
		if desc == "" {
			desc = sanitizeText(parsed.Error, cfg, maxErrorBodyRunes)
		}
		if desc == "" {
			desc = sanitizeText(body, cfg, maxErrorBodyRunes)
		}
		msg := fmt.Sprintf("获取 Google access_token 失败（HTTP %d）：%s", status, desc)
		return "", errors.New(msg)
	}
	return parsed.AccessToken, nil
}

func (googleIndexingEngine) Submit(ctx context.Context, cfg EngineConfig, urls []string) (Result, error) {
	sa, priv, err := parseServiceAccount(strings.TrimSpace(cfg.GoogleServiceAccount))
	if err != nil {
		return Result{}, err
	}
	token, err := googleAccessToken(ctx, cfg, sa, priv)
	if err != nil {
		return Result{Message: err.Error()}, err
	}
	// access_token 也需要脱敏，复制配置将其纳入 secrets()。
	sanCfg := cfg
	sanCfg.WebhookToken = token

	publishURL := strings.TrimSpace(cfg.GooglePublishURL)
	if publishURL == "" {
		publishURL = DefaultGooglePublishURL
	}
	successCount := 0
	failCount := 0
	lastStatus := 0
	firstErr := ""
	responses := make([]string, 0, len(urls))
	for _, u := range urls {
		body, _ := json.Marshal(struct {
			URL  string `json:"url"`
			Type string `json:"type"`
		}{URL: u, Type: "URL_UPDATED"})
		req, rerr := newRequest(ctx, http.MethodPost, publishURL, body)
		if rerr != nil {
			failCount++
			if firstErr == "" {
				firstErr = sanitizeText(rerr.Error(), sanCfg, maxErrorBodyRunes)
			}
			continue
		}
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Authorization", "Bearer "+token)
		status, respBody, derr := doRequest(ctx, sanCfg, req)
		if derr != nil {
			failCount++
			if firstErr == "" {
				firstErr = sanitizeText(derr.Error(), sanCfg, maxErrorBodyRunes)
			}
			continue
		}
		lastStatus = status
		if status >= 200 && status < 300 {
			successCount++
		} else {
			failCount++
			if firstErr == "" {
				_, rj := sanitizedError(sanCfg, status, respBody, "Google Indexing API 通知失败")
				firstErr = rj
			}
		}
		if len(responses) < 5 {
			responses = append(responses, sanitizeText(respBody, sanCfg, 300))
		}
	}
	respJSON := sanitizeText(`{"responses":[`+strings.Join(responses, ",")+`]}`, sanCfg, maxResponseRunes)
	msg := fmt.Sprintf("Google Indexing API 成功 %d 条，失败 %d 条", successCount, failCount)
	if failCount > 0 {
		if firstErr != "" {
			msg += "：" + firstErr
		}
		return Result{
			HTTPStatus:     lastStatus,
			SubmittedCount: successCount,
			Message:        msg,
			ResponseJSON:   respJSON,
		}, errors.New(msg)
	}
	return Result{
		HTTPStatus:     lastStatus,
		SubmittedCount: successCount,
		Message:        msg,
		ResponseJSON:   respJSON,
	}, nil
}

// ---------------------------------------------------------------------------
// 5. 360 搜索主动推送（接口以 360 站长平台当前说明为准）
// ---------------------------------------------------------------------------

type so360Engine struct{}

func (so360Engine) ID() string { return EngineSo360 }

func (so360Engine) Submit(ctx context.Context, cfg EngineConfig, urls []string) (Result, error) {
	host := siteHost(cfg.SiteURL)
	if !validHTTPURL(baseSiteURL(cfg.SiteURL)) {
		return Result{}, errors.New("请先在站点设置中配置有效的 site_url（http/https）")
	}
	token := strings.TrimSpace(cfg.So360Token)
	if token == "" {
		return Result{}, errors.New("360 搜索主动推送未配置 token")
	}
	endpoint := strings.TrimSpace(cfg.So360Endpoint)
	if endpoint == "" {
		endpoint = DefaultSo360Endpoint
	}
	u, err := url.Parse(endpoint)
	if err != nil || !validHTTPURL(endpoint) {
		return Result{}, errors.New("360 推送 endpoint 无效")
	}
	q := u.Query()
	q.Set("site", host)
	q.Set("token", token)
	u.RawQuery = q.Encode()

	req, err := newRequest(ctx, http.MethodPost, u.String(), []byte(strings.Join(urls, "\n")))
	if err != nil {
		return Result{}, err
	}
	req.Header.Set("Content-Type", "text/plain; charset=utf-8")
	status, respBody, err := doRequest(ctx, cfg, req)
	if err != nil {
		return Result{}, fmt.Errorf("360 推送提交失败：%s", sanitizeText(err.Error(), cfg, maxErrorBodyRunes))
	}
	respJSON := sanitizeText(respBody, cfg, maxResponseRunes)
	if status < 200 || status >= 300 {
		msg, _ := sanitizedError(cfg, status, respBody, "360 推送提交失败")
		return Result{HTTPStatus: status, Message: msg, ResponseJSON: respJSON}, errors.New(msg)
	}
	var parsed struct {
		Success int    `json:"success"`
		Message string `json:"message"`
		Error   string `json:"error"`
	}
	if json.Unmarshal([]byte(respBody), &parsed) == nil {
		if parsed.Error != "" {
			msg := "360 推送返回错误：" + sanitizeText(parsed.Error, cfg, maxErrorBodyRunes)
			return Result{HTTPStatus: status, Message: msg, ResponseJSON: respJSON}, errors.New(msg)
		}
	}
	count := len(urls)
	msg := fmt.Sprintf("已通知 360 搜索主动推送，共 %d 条", count)
	if parsed.Message != "" {
		msg += "（" + sanitizeText(parsed.Message, cfg, maxErrorBodyRunes) + "）"
	}
	return Result{
		HTTPStatus:     status,
		SubmittedCount: count,
		Message:        msg,
		ResponseJSON:   respJSON,
	}, nil
}

// ---------------------------------------------------------------------------
// 6. 自定义 Webhook（搜狗/神马/自建服务）
// ---------------------------------------------------------------------------

type customWebhookEngine struct{}

func (customWebhookEngine) ID() string { return EngineCustomWebhook }

func renderWebhookTemplate(tpl string, urls []string, cfg EngineConfig) string {
	urlsJSON, _ := json.Marshal(urls)
	single := ""
	if len(urls) == 1 {
		b, _ := json.Marshal(urls[0])
		single = string(b)
	}
	r := strings.NewReplacer(
		"{{urls}}", string(urlsJSON),
		"{{url}}", single,
		"{{site_url}}", baseSiteURL(cfg.SiteURL),
		"{{token}}", cfg.WebhookToken,
	)
	return r.Replace(tpl)
}

func (customWebhookEngine) Submit(ctx context.Context, cfg EngineConfig, urls []string) (Result, error) {
	endpoint := strings.TrimSpace(cfg.WebhookEndpoint)
	if !validHTTPURL(endpoint) {
		return Result{}, errors.New("自定义 Webhook 未配置有效的 endpoint（http/https）")
	}
	method := strings.ToUpper(strings.TrimSpace(cfg.WebhookMethod))
	if method == "" {
		method = DefaultWebhookMethod
	}
	if method != http.MethodPost && method != http.MethodPut {
		return Result{}, errors.New("自定义 Webhook method 仅支持 POST 或 PUT")
	}
	headers := make(map[string]string)
	if h := strings.TrimSpace(cfg.WebhookHeaders); h != "" && h != "{}" {
		if err := json.Unmarshal([]byte(h), &headers); err != nil {
			return Result{}, errors.New("自定义 Webhook headers_json 必须是 JSON 对象")
		}
	}
	tpl := cfg.WebhookBodyTemplate
	if strings.TrimSpace(tpl) == "" {
		tpl = `{"urls":{{urls}}}`
	}
	if !cfg.WebhookBatchMode && len(urls) > 1 {
		// batch_mode=false 时逐条发送，确保 {{url}} 与逐条语义成立。
		totalSuccess := 0
		lastStatus := 0
		lastMsg := ""
		lastResp := ""
		for _, u := range urls {
			res, err := (customWebhookEngine{}).Submit(ctx, cfg, []string{u})
			lastStatus = res.HTTPStatus
			lastMsg = res.Message
			lastResp = res.ResponseJSON
			if err == nil {
				totalSuccess++
			}
		}
		if totalSuccess < len(urls) {
			return Result{
				HTTPStatus: lastStatus, SubmittedCount: totalSuccess,
				Message:      fmt.Sprintf("Webhook 逐条提交成功 %d/%d：%s", totalSuccess, len(urls), lastMsg),
				ResponseJSON: lastResp,
			}, errors.New(fmt.Sprintf("Webhook 逐条提交成功 %d/%d：%s", totalSuccess, len(urls), lastMsg))
		}
		return Result{
			HTTPStatus: lastStatus, SubmittedCount: totalSuccess,
			Message:      fmt.Sprintf("Webhook 逐条提交成功 %d/%d", totalSuccess, len(urls)),
			ResponseJSON: lastResp,
		}, nil
	}

	body := renderWebhookTemplate(tpl, urls, cfg)
	req, err := newRequest(ctx, method, endpoint, []byte(body))
	if err != nil {
		return Result{}, err
	}
	req.Header.Set("Content-Type", "application/json")
	hasAuth := false
	for k, v := range headers {
		if strings.EqualFold(k, "Authorization") {
			hasAuth = true
		}
		req.Header.Set(k, renderWebhookTemplate(v, urls, cfg))
	}
	if token := strings.TrimSpace(cfg.WebhookToken); token != "" && !hasAuth {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	status, respBody, err := doRequest(ctx, cfg, req)
	if err != nil {
		return Result{}, fmt.Errorf("Webhook 提交失败：%s", sanitizeText(err.Error(), cfg, maxErrorBodyRunes))
	}
	respJSON := sanitizeText(respBody, cfg, maxResponseRunes)
	if status < 200 || status >= 300 {
		msg, _ := sanitizedError(cfg, status, respBody, "Webhook 提交失败")
		return Result{HTTPStatus: status, Message: msg, ResponseJSON: respJSON}, errors.New(msg)
	}
	return Result{
		HTTPStatus:     status,
		SubmittedCount: len(urls),
		Message:        fmt.Sprintf("已通知自定义 Webhook，共 %d 条（HTTP %d）", len(urls), status),
		ResponseJSON:   respJSON,
	}, nil
}

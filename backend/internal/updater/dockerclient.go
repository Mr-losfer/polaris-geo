package updater

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"
)

type dockerClient struct {
	socket string
	hc     *http.Client
}

func newDockerClient(socket string) *dockerClient {
	tr := &http.Transport{
		DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			d := &net.Dialer{Timeout: 5 * time.Second}
			return d.DialContext(ctx, "unix", socket)
		},
	}
	return &dockerClient{socket: socket, hc: &http.Client{Transport: tr}}
}

func (d *dockerClient) request(ctx context.Context, method, path string, query url.Values, body any) (*http.Response, error) {
	target := "http://docker" + path
	if len(query) > 0 {
		target += "?" + query.Encode()
	}
	var rdr io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			return nil, fmt.Errorf("序列化 Docker 请求失败：%w", err)
		}
		rdr = bytes.NewReader(raw)
	}
	req, err := http.NewRequestWithContext(ctx, method, target, rdr)
	if err != nil {
		return nil, err
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	return d.hc.Do(req)
}

func dockerErr(resp *http.Response) error {
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 16*1024))
	var e struct {
		Message string `json:"message"`
	}
	if json.Unmarshal(body, &e) == nil && strings.TrimSpace(e.Message) != "" {
		return fmt.Errorf("Docker API 错误（HTTP %d）：%s", resp.StatusCode, e.Message)
	}
	msg := strings.TrimSpace(string(body))
	if msg == "" {
		msg = http.StatusText(resp.StatusCode)
	}
	return fmt.Errorf("Docker API 错误（HTTP %d）：%s", resp.StatusCode, msg)
}

type ContainerInspect struct {
	ID              string         `json:"Id"`
	Name            string         `json:"Name"`
	Config          map[string]any `json:"Config"`
	HostConfig      map[string]any `json:"HostConfig"`
	NetworkSettings struct {
		Networks map[string]map[string]any `json:"Networks"`
	} `json:"NetworkSettings"`
	State struct {
		Running bool `json:"Running"`
	} `json:"State"`
}

type ContainerSummary struct {
	ID    string   `json:"Id"`
	Names []string `json:"Names"`
	Image string   `json:"Image"`
	State string   `json:"State"`
}

func (d *dockerClient) inspect(ctx context.Context, id string) (*ContainerInspect, error) {
	resp, err := d.request(ctx, http.MethodGet, "/containers/"+url.PathEscape(id)+"/json", nil, nil)
	if err != nil {
		return nil, fmt.Errorf("连接 Docker 失败：%w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, dockerErr(resp)
	}
	var out ContainerInspect
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return nil, fmt.Errorf("解析容器信息失败：%w", err)
	}
	return &out, nil
}

func (d *dockerClient) list(ctx context.Context) ([]ContainerSummary, error) {
	q := url.Values{}
	q.Set("all", "1")
	resp, err := d.request(ctx, http.MethodGet, "/containers/json", q, nil)
	if err != nil {
		return nil, fmt.Errorf("连接 Docker 失败：%w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, dockerErr(resp)
	}
	var out []ContainerSummary
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return nil, fmt.Errorf("解析容器列表失败：%w", err)
	}
	return out, nil
}

// pullImage pulls image:tag and consumes the progress stream until completion.
func (d *dockerClient) pullImage(ctx context.Context, image, tag string) error {
	q := url.Values{}
	q.Set("fromImage", image)
	if tag != "" {
		q.Set("tag", tag)
	}
	resp, err := d.request(ctx, http.MethodPost, "/images/create", q, nil)
	if err != nil {
		return fmt.Errorf("连接 Docker 失败：%w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return dockerErr(resp)
	}
	dec := json.NewDecoder(resp.Body)
	for {
		var msg struct {
			Error       string `json:"error"`
			ErrorDetail *struct {
				Message string `json:"message"`
			} `json:"errorDetail"`
		}
		if err := dec.Decode(&msg); err != nil {
			if err == io.EOF {
				break
			}
			return fmt.Errorf("读取镜像拉取进度失败：%w", err)
		}
		if msg.Error != "" {
			return fmt.Errorf("拉取镜像失败：%s", msg.Error)
		}
		if msg.ErrorDetail != nil && msg.ErrorDetail.Message != "" {
			return fmt.Errorf("拉取镜像失败：%s", msg.ErrorDetail.Message)
		}
	}
	return nil
}

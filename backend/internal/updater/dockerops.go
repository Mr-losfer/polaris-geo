package updater

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"strings"
)

func (d *dockerClient) create(ctx context.Context, name string, body any) (string, error) {
	q := url.Values{}
	q.Set("name", name)
	resp, err := d.request(ctx, http.MethodPost, "/containers/create", q, body)
	if err != nil {
		return "", fmt.Errorf("连接 Docker 失败：%w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", dockerErr(resp)
	}
	var out struct {
		ID       string   `json:"Id"`
		Message  string   `json:"message"`
		Warnings []string `json:"Warnings"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return "", fmt.Errorf("解析创建容器响应失败：%w", err)
	}
	if out.ID == "" {
		return "", fmt.Errorf("创建容器失败：%s", out.Message)
	}
	return out.ID, nil
}

func (d *dockerClient) start(ctx context.Context, id string) error {
	resp, err := d.request(ctx, http.MethodPost, "/containers/"+url.PathEscape(id)+"/start", nil, nil)
	if err != nil {
		return fmt.Errorf("连接 Docker 失败：%w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotModified || resp.StatusCode == http.StatusNoContent || resp.StatusCode == http.StatusOK {
		return nil
	}
	return dockerErr(resp)
}

func (d *dockerClient) stop(ctx context.Context, id string, timeoutSec int) error {
	q := url.Values{}
	q.Set("t", fmt.Sprintf("%d", timeoutSec))
	resp, err := d.request(ctx, http.MethodPost, "/containers/"+url.PathEscape(id)+"/stop", q, nil)
	if err != nil {
		return fmt.Errorf("连接 Docker 失败：%w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotModified || resp.StatusCode == http.StatusNoContent || resp.StatusCode == http.StatusOK {
		return nil
	}
	return dockerErr(resp)
}

func (d *dockerClient) rename(ctx context.Context, id, newName string) error {
	q := url.Values{}
	q.Set("name", newName)
	resp, err := d.request(ctx, http.MethodPost, "/containers/"+url.PathEscape(id)+"/rename", q, nil)
	if err != nil {
		return fmt.Errorf("连接 Docker 失败：%w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNoContent || resp.StatusCode == http.StatusOK {
		return nil
	}
	return dockerErr(resp)
}

func (d *dockerClient) remove(ctx context.Context, id string, force bool) error {
	q := url.Values{}
	if force {
		q.Set("force", "1")
	} else {
		q.Set("force", "0")
	}
	resp, err := d.request(ctx, http.MethodDelete, "/containers/"+url.PathEscape(id), q, nil)
	if err != nil {
		return fmt.Errorf("连接 Docker 失败：%w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNoContent || resp.StatusCode == http.StatusOK || resp.StatusCode == http.StatusNotFound {
		_, _ = io.Copy(io.Discard, resp.Body)
		return nil
	}
	return dockerErr(resp)
}

var containerIDPattern = regexp.MustCompile(`[0-9a-f]{64}`)

func extractContainerID(text string) string {
	return containerIDPattern.FindString(text)
}

func readCgroupContainerID() string {
	for _, p := range []string{"/proc/self/cgroup", "/proc/self/mountinfo"} {
		data, err := os.ReadFile(p)
		if err != nil {
			continue
		}
		if id := extractContainerID(string(data)); id != "" {
			return id
		}
	}
	return ""
}

// findCurrent locates the container running this process.
func (d *dockerClient) findCurrent(ctx context.Context) (id, name string, err error) {
	cgID := readCgroupContainerID()
	hostname, _ := os.Hostname()
	hostname = strings.TrimSpace(hostname)
	list, err := d.list(ctx)
	if err != nil {
		return "", "", err
	}
	var match *ContainerSummary
	for i := range list {
		cid := list[i].ID
		if cgID != "" && (strings.HasPrefix(cid, cgID) || strings.HasPrefix(cgID, cid)) {
			match = &list[i]
			break
		}
		if hostname != "" && len(hostname) >= 12 && (cid == hostname || strings.HasPrefix(cid, hostname)) {
			match = &list[i]
			break
		}
	}
	if match == nil {
		return "", "", errors.New("无法定位当前容器（请确认容器挂载了 docker.sock）")
	}
	name = ""
	for _, n := range match.Names {
		if nn := strings.TrimPrefix(n, "/"); nn != "" {
			name = nn
			break
		}
	}
	if insp, ierr := d.inspect(ctx, match.ID); ierr == nil && insp.Name != "" {
		name = strings.TrimPrefix(insp.Name, "/")
	}
	if name == "" {
		return "", "", errors.New("无法获取当前容器名称")
	}
	return match.ID, name, nil
}

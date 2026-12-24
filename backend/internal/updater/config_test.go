package updater

import (
	"encoding/json"
	"testing"

	"github.com/Mr-losfer/polaris-geo/backend/internal/store"
)

func newTestStore(t *testing.T) *store.Store {
	t.Helper()
	st, err := store.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	if _, err := st.EnsureSecret("unit-test-secret"); err != nil {
		t.Fatal(err)
	}
	return st
}

func sampleInspect() *ContainerInspect {
	raw := `{
		"Id":"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
		"Name":"/polaris",
		"Config":{
			"Hostname":"aaaaaaaaaaaa","Domainname":"",
			"Image":"ghcr.io/mr-losfer/polaris-geo:v0.1.0",
			"Env":["PATH=/usr/local/bin:/usr/bin","HOSTNAME=aaaaaaaaaaaa","POLARIS_DB_PATH=/app/data/polaris.db"],
			"Labels":{"com.docker.compose.project":"polaris-geo"},
			"WorkingDir":"/app","User":"polaris",
			"Entrypoint":["/app/polaris"],"Cmd":null
		},
		"HostConfig":{
			"Binds":["polaris-data:/app/data"],
			"PortBindings":{"8080/tcp":[{"HostIp":"","HostPort":"8080"}]},
			"NetworkMode":"polaris-net",
			"RestartPolicy":{"Name":"unless-stopped","MaximumRetryCount":0},
			"Mounts":[{"Type":"volume","Source":"polaris-data","Target":"/app/data"}],
			"AutoRemove":false
		},
		"NetworkSettings":{"Networks":{"polaris-net":{"Aliases":["polaris"],"IPAddress":"172.18.0.5","Gateway":"172.18.0.1"}}},
		"State":{"Running":true}
	}`
	var out ContainerInspect
	if err := json.Unmarshal([]byte(raw), &out); err != nil {
		panic(err)
	}
	return &out
}

func TestBuildHelperCreateBody(t *testing.T) {
	orig := sampleInspect()
	body := BuildHelperCreateBody(orig, "ghcr.io/mr-losfer/polaris-geo:v0.2.0", "target-id", "polaris", "ghcr.io/mr-losfer/polaris-geo:v0.2.0")

	if body["Image"] != "ghcr.io/mr-losfer/polaris-geo:v0.2.0" {
		t.Errorf("image = %v", body["Image"])
	}
	ep, _ := body["Entrypoint"].([]string)
	if len(ep) != 1 || ep[0] != "/app/polaris" {
		t.Errorf("entrypoint = %v", ep)
	}
	cmd, _ := body["Cmd"].([]string)
	wantCmd := []string{"self-update", "helper", "--target", "target-id", "--name", "polaris", "--image", "ghcr.io/mr-losfer/polaris-geo:v0.2.0"}
	if len(cmd) != len(wantCmd) {
		t.Fatalf("cmd = %v", cmd)
	}
	for i := range wantCmd {
		if cmd[i] != wantCmd[i] {
			t.Fatalf("cmd[%d] = %q, want %q", i, cmd[i], wantCmd[i])
		}
	}
	env, _ := body["Env"].([]string)
	foundDB := false
	for _, e := range env {
		if e == "HOSTNAME=aaaaaaaaaaaa" {
			t.Errorf("helper env should drop HOSTNAME")
		}
		if e == "POLARIS_DB_PATH=/app/data/polaris.db" {
			foundDB = true
		}
	}
	if !foundDB {
		t.Errorf("helper env lost POLARIS_DB_PATH: %v", env)
	}
	hc, _ := body["HostConfig"].(map[string]any)
	binds, _ := hc["Binds"].([]string)
	hasData, hasSock := false, false
	for _, b := range binds {
		if b == "polaris-data:/app/data" {
			hasData = true
		}
		if b == "/var/run/docker.sock:/var/run/docker.sock" {
			hasSock = true
		}
	}
	if !hasData || !hasSock {
		t.Errorf("helper binds = %v", binds)
	}
	if hc["AutoRemove"] != true {
		t.Errorf("helper AutoRemove = %v", hc["AutoRemove"])
	}
	if rp, ok := hc["RestartPolicy"].(map[string]any); !ok || rp["Name"] != "no" {
		t.Errorf("helper RestartPolicy = %v", hc["RestartPolicy"])
	}
	if pb, ok := hc["PortBindings"].(map[string]any); !ok || len(pb) != 0 {
		t.Errorf("helper PortBindings should be cleared, got %v", hc["PortBindings"])
	}
	nc, ok := body["NetworkingConfig"].(map[string]any)
	if !ok {
		t.Fatalf("missing NetworkingConfig")
	}
	eps, _ := nc["EndpointsConfig"].(map[string]any)
	if _, ok := eps["polaris-net"]; !ok {
		t.Errorf("network endpoints = %v", eps)
	}
}

func TestBuildRebuildCreateBody(t *testing.T) {
	orig := sampleInspect()
	body := BuildRebuildCreateBody(orig, "ghcr.io/mr-losfer/polaris-geo:v0.2.0")
	if body["Image"] != "ghcr.io/mr-losfer/polaris-geo:v0.2.0" {
		t.Errorf("image = %v", body["Image"])
	}
	if _, exists := body["Hostname"]; exists {
		t.Errorf("Hostname should be removed so Docker assigns a new one")
	}
	if body["User"] != "polaris" {
		t.Errorf("User = %v", body["User"])
	}
	if body["WorkingDir"] != "/app" {
		t.Errorf("WorkingDir = %v", body["WorkingDir"])
	}
	env, _ := body["Env"].([]string)
	for _, e := range env {
		if e == "HOSTNAME=aaaaaaaaaaaa" {
			t.Errorf("Env HOSTNAME should be filtered")
		}
	}
	hc, _ := body["HostConfig"].(map[string]any)
	if hc["NetworkMode"] != "polaris-net" {
		t.Errorf("NetworkMode = %v", hc["NetworkMode"])
	}
	if hc["AutoRemove"] != false {
		t.Errorf("AutoRemove should be preserved as false")
	}
	if pb, ok := hc["PortBindings"].(map[string]any); !ok || len(pb) != 1 {
		t.Errorf("PortBindings should be preserved: %v", hc["PortBindings"])
	}
	if rp, ok := hc["RestartPolicy"].(map[string]any); !ok || rp["Name"] != "unless-stopped" {
		t.Errorf("RestartPolicy = %v", hc["RestartPolicy"])
	}
	if _, ok := body["NetworkingConfig"].(map[string]any); !ok {
		t.Errorf("NetworkingConfig missing")
	}
}

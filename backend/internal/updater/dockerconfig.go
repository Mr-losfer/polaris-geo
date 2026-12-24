package updater

import (
	"encoding/json"
	"strings"
)

func deepCopyMap(in map[string]any) map[string]any {
	out := map[string]any{}
	if len(in) == 0 {
		return out
	}
	raw, err := json.Marshal(in)
	if err != nil {
		return out
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		return map[string]any{}
	}
	return out
}

func toStringSlice(v any) []string {
	switch t := v.(type) {
	case []string:
		return append([]string(nil), t...)
	case []any:
		out := make([]string, 0, len(t))
		for _, it := range t {
			if s, ok := it.(string); ok {
				out = append(out, s)
			}
		}
		return out
	}
	return nil
}

func filterEnv(env []string, dropKey string) []string {
	prefix := dropKey + "="
	out := make([]string, 0, len(env))
	for _, e := range env {
		if strings.HasPrefix(e, prefix) {
			continue
		}
		out = append(out, e)
	}
	return out
}

// buildNetworkingConfig recreates network endpoints (aliases/IPAM) from the old container.
func buildNetworkingConfig(orig *ContainerInspect) map[string]any {
	if orig == nil || len(orig.NetworkSettings.Networks) == 0 {
		return nil
	}
	eps := map[string]any{}
	for name, ep := range orig.NetworkSettings.Networks {
		m := map[string]any{}
		if a, ok := ep["Aliases"]; ok && a != nil {
			m["Aliases"] = a
		}
		if ipam, ok := ep["IPAMConfig"]; ok && ipam != nil {
			m["IPAMConfig"] = ipam
		}
		if opts, ok := ep["DriverOpts"]; ok && opts != nil {
			m["DriverOpts"] = opts
		}
		eps[name] = m
	}
	return map[string]any{"EndpointsConfig": eps}
}

// BuildHelperCreateBody builds the one-shot helper container create request.
// It keeps env/labels/mounts/network of the original container, mounts the docker
// socket, clears port bindings (to avoid conflicting with the still-running
// original), and sets AutoRemove with no restart policy.
func BuildHelperCreateBody(orig *ContainerInspect, helperImage, targetID, targetName, newImage string) map[string]any {
	cfg := orig.Config
	env := filterEnv(toStringSlice(cfg["Env"]), "HOSTNAME")

	hostConfig := deepCopyMap(orig.HostConfig)
	binds := toStringSlice(hostConfig["Binds"])
	hasSock := false
	for _, b := range binds {
		if strings.Contains(b, "docker.sock") {
			hasSock = true
			break
		}
	}
	if !hasSock {
		binds = append(binds, "/var/run/docker.sock:/var/run/docker.sock")
	}
	hostConfig["Binds"] = binds
	// PortBindings must be empty for the helper: the original container still
	// owns the host ports while the helper is starting.
	hostConfig["PortBindings"] = map[string]any{}
	// AutoRemove conflicts with restart policies, so the helper never restarts.
	hostConfig["AutoRemove"] = true
	hostConfig["RestartPolicy"] = map[string]any{"Name": "no", "MaximumRetryCount": 0}

	body := map[string]any{
		"Image":      helperImage,
		"Entrypoint": []string{"/app/polaris"},
		"Cmd": []string{
			"self-update", "helper",
			"--target", targetID,
			"--name", targetName,
			"--image", newImage,
		},
		"Env":        env,
		"Labels":     deepCopyMap(toMap(cfg["Labels"])),
		"WorkingDir": cfg["WorkingDir"],
		"HostConfig": hostConfig,
	}
	if u, ok := cfg["User"]; ok {
		body["User"] = u
	}
	if nc := buildNetworkingConfig(orig); nc != nil {
		body["NetworkingConfig"] = nc
	}
	return body
}

func toMap(v any) map[string]any {
	if m, ok := v.(map[string]any); ok {
		return m
	}
	return nil
}

// BuildRebuildCreateBody recreates the original container config with a new image.
func BuildRebuildCreateBody(orig *ContainerInspect, newImage string) map[string]any {
	cfg := deepCopyMap(orig.Config)
	// Let Docker assign a fresh hostname based on the new container ID.
	delete(cfg, "Hostname")
	delete(cfg, "Domainname")
	cfg["Image"] = newImage
	cfg["Env"] = filterEnv(toStringSlice(cfg["Env"]), "HOSTNAME")

	body := map[string]any{}
	for k, v := range cfg {
		body[k] = v
	}
	body["HostConfig"] = deepCopyMap(orig.HostConfig)
	if nc := buildNetworkingConfig(orig); nc != nil {
		body["NetworkingConfig"] = nc
	}
	return body
}

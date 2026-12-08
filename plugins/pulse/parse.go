// Parsing of Pulse's /api/state, taken from CasaDash's built-in Pulse
// widget (internal/pulse) so the plugin understands the same versions.
// Current Pulse serves a unified `resources` list plus `activeAlerts`; older
// versions served separate `nodes`/`vms`/`containers` arrays.

package pulse

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"
)

// Resource is one thing Pulse monitors.
type Resource struct {
	ID        string  `json:"id"`
	Type      string  `json:"type"` // as reported by Pulse: node, vm, system-container, docker-host, ...
	Kind      string  `json:"kind"` // normalized: node | vm | lxc | docker-host | docker | host | storage | pbs | other
	Name      string  `json:"name"`
	Parent    string  `json:"parent,omitempty"`
	Status    string  `json:"status"`
	Up        bool    `json:"up"`
	CPU       float64 `json:"cpu"` // percent, -1 = unknown
	MemPct    float64 `json:"memPct"`
	MemUsed   float64 `json:"memUsed"`
	MemTotal  float64 `json:"memTotal"`
	DiskPct   float64 `json:"diskPct"`
	DiskUsed  float64 `json:"diskUsed"`
	DiskTotal float64 `json:"diskTotal"`
	Uptime    float64 `json:"uptime"`
	Incidents int     `json:"incidents,omitempty"`
}

type Alert struct {
	ID       string `json:"id"`
	Level    string `json:"level"` // warning | critical
	Resource string `json:"resource"`
	Message  string `json:"message"`
	Since    string `json:"since,omitempty"`
}

type Count struct {
	Total int `json:"total"`
	Up    int `json:"up"`
}

type Data struct {
	Resources []Resource       `json:"resources"`
	Alerts    []Alert          `json:"alerts"`
	Counts    map[string]Count `json:"counts"` // by Kind
	Format    string           `json:"format"` // "resources" (current Pulse) or "legacy"
}

// slimResource holds only the fields Parse reads. Pulse's /api/state can be
// several MB (labels, metric history, catalogs); decoding all of it into
// maps is slow inside WebAssembly, so ParseJSON skips everything else.
type slimResource struct {
	ID            json.RawMessage `json:"id"`
	Type          json.RawMessage `json:"type"`
	Technology    json.RawMessage `json:"technology"`
	PlatformType  json.RawMessage `json:"platformType"`
	DisplayName   json.RawMessage `json:"displayName"`
	Name          json.RawMessage `json:"name"`
	ParentName    json.RawMessage `json:"parentName"`
	ParentID      json.RawMessage `json:"parentId"`
	Status        json.RawMessage `json:"status"`
	Uptime        json.RawMessage `json:"uptime"`
	IncidentCount json.RawMessage `json:"incidentCount"`
	CPU           json.RawMessage `json:"cpu"`
	Memory        json.RawMessage `json:"memory"`
	Disk          json.RawMessage `json:"disk"`
}

func (r slimResource) toMap() map[string]any {
	m := map[string]any{}
	for k, raw := range map[string]json.RawMessage{
		"id": r.ID, "type": r.Type, "technology": r.Technology, "platformType": r.PlatformType,
		"displayName": r.DisplayName, "name": r.Name, "parentName": r.ParentName, "parentId": r.ParentID,
		"status": r.Status, "uptime": r.Uptime, "incidentCount": r.IncidentCount,
		"cpu": r.CPU, "memory": r.Memory, "disk": r.Disk,
	} {
		var v any
		if len(raw) > 0 && json.Unmarshal(raw, &v) == nil && v != nil {
			m[k] = v
		}
	}
	return m
}

// ParseJSON parses the raw /api/state body, reading only what it needs.
func ParseJSON(body []byte) (*Data, error) {
	var doc struct {
		Resources    []slimResource   `json:"resources"`
		ActiveAlerts []map[string]any `json:"activeAlerts"`
	}
	if err := json.Unmarshal(body, &doc); err != nil || len(doc.Resources) == 0 {
		// older Pulse (nodes/vms/containers) or an odd shape: read it all
		var raw map[string]any
		if err := json.Unmarshal(body, &raw); err != nil {
			return nil, err
		}
		return Parse(raw), nil
	}
	res := make([]any, 0, len(doc.Resources))
	for _, r := range doc.Resources {
		res = append(res, r.toMap())
	}
	alerts := make([]any, 0, len(doc.ActiveAlerts))
	for _, a := range doc.ActiveAlerts {
		alerts = append(alerts, a)
	}
	return Parse(map[string]any{"resources": res, "activeAlerts": alerts}), nil
}

// ignored reports resource types that are not things that run: Docker
// images, networks and volumes. Counting them made "Containers" show
// hundreds when a host has a few dozen.
func ignored(typ string) bool {
	switch strings.ToLower(typ) {
	case "docker-image", "docker-network", "docker-volume", "image", "network", "volume":
		return true
	}
	return false
}

// Parse converts a Pulse /api/state document into Data.
func Parse(raw map[string]any) *Data {
	d := &Data{Resources: []Resource{}, Alerts: []Alert{}, Counts: map[string]Count{}}
	if res := list(raw, "resources"); len(res) > 0 {
		d.Format = "resources"
		byID := map[string]string{}
		for _, r := range res {
			byID[str(r, "id")] = firstNonEmpty(str(r, "displayName"), str(r, "name"))
		}
		for _, r := range res {
			if !ignored(str(r, "type")) {
				d.Resources = append(d.Resources, fromResource(r, byID))
			}
		}
	} else {
		d.Format = "legacy"
		d.Resources = append(d.Resources, legacy(raw)...)
	}
	normalizeCPU(d.Resources)

	for _, a := range list(raw, "activeAlerts") {
		d.Alerts = append(d.Alerts, Alert{
			ID:       str(a, "id"),
			Level:    strings.ToLower(str(a, "level")),
			Resource: firstNonEmpty(str(a, "resourceName"), str(a, "resourceId")),
			Message:  firstNonEmpty(str(a, "summary"), str(a, "message")),
			Since:    str(a, "startTime"),
		})
	}
	sort.SliceStable(d.Alerts, func(i, j int) bool {
		return d.Alerts[i].Level == "critical" && d.Alerts[j].Level != "critical"
	})

	for _, r := range d.Resources {
		c := d.Counts[r.Kind]
		c.Total++
		if r.Up {
			c.Up++
		}
		d.Counts[r.Kind] = c
	}
	sort.SliceStable(d.Resources, func(i, j int) bool {
		a, b := d.Resources[i], d.Resources[j]
		if kindOrder(a.Kind) != kindOrder(b.Kind) {
			return kindOrder(a.Kind) < kindOrder(b.Kind)
		}
		if a.Up != b.Up {
			return a.Up
		}
		return strings.ToLower(a.Name) < strings.ToLower(b.Name)
	})
	return d
}

func fromResource(r map[string]any, byID map[string]string) Resource {
	typ := str(r, "type")
	res := Resource{
		ID:        str(r, "id"),
		Type:      typ,
		Kind:      kindOf(typ, str(r, "technology"), str(r, "platformType")),
		Name:      firstNonEmpty(str(r, "displayName"), str(r, "name"), str(r, "id")),
		Parent:    firstNonEmpty(str(r, "parentName"), byID[str(r, "parentId")]),
		Status:    strings.ToLower(str(r, "status")),
		CPU:       -1,
		Uptime:    num(r, "uptime"),
		Incidents: int(num(r, "incidentCount")),
	}
	if m, ok := r["cpu"].(map[string]any); ok {
		res.CPU = num(m, "current")
	} else if v, ok := r["cpu"].(float64); ok {
		res.CPU = v
	}
	res.MemPct, res.MemUsed, res.MemTotal = metric(r["memory"])
	res.DiskPct, res.DiskUsed, res.DiskTotal = metric(r["disk"])
	res.Up = isUp(res.Status)
	return res
}

// metric reads a ResourceMetricFrontend {current, used, total}: percent from used/total
// when both are present, else `current` (assumed percent).
func metric(v any) (pct, used, total float64) {
	m, ok := v.(map[string]any)
	if !ok {
		return 0, 0, 0
	}
	used, total = num(m, "used"), num(m, "total")
	if total > 0 {
		pct = used / total * 100
	} else {
		pct = num(m, "current", "usage")
		if pct > 0 && pct <= 1 {
			pct *= 100
		}
	}
	return round1(pct), used, total
}

func legacy(raw map[string]any) []Resource {
	var out []Resource
	add := func(key, defKind string) {
		for _, g := range list(raw, key) {
			kind := defKind
			switch strings.ToLower(str(g, "type")) {
			case "qemu", "vm":
				kind = "vm"
			case "lxc":
				kind = "lxc"
			}
			r := Resource{
				ID:     str(g, "id"),
				Type:   str(g, "type"),
				Kind:   kind,
				Name:   firstNonEmpty(str(g, "name"), str(g, "node"), str(g, "host")),
				Parent: str(g, "node"),
				Status: strings.ToLower(str(g, "status", "connectionHealth")),
				CPU:    num(g, "cpu"),
				Uptime: num(g, "uptime"),
			}
			if kind == "node" {
				r.Parent = ""
			}
			r.MemUsed, r.MemTotal = sub(g, "memory", "used", "mem"), sub(g, "memory", "total", "maxmem")
			r.DiskUsed, r.DiskTotal = sub(g, "disk", "used", "disk"), sub(g, "disk", "total", "maxdisk")
			if r.MemTotal > 0 {
				r.MemPct = round1(r.MemUsed / r.MemTotal * 100)
			}
			if r.DiskTotal > 0 {
				r.DiskPct = round1(r.DiskUsed / r.DiskTotal * 100)
			}
			r.Up = isUp(r.Status)
			out = append(out, r)
		}
	}
	add("nodes", "node")
	add("vms", "vm")
	add("containers", "lxc")
	return out
}

// normalizeCPU: Proxmox-style values are 0..1 fractions. If no value exceeds 1, scale them.
func normalizeCPU(rs []Resource) {
	frac := false
	for _, r := range rs {
		if r.CPU > 1.0001 {
			return
		}
		if r.CPU > 0 {
			frac = true
		}
	}
	if !frac {
		return
	}
	for i := range rs {
		if rs[i].CPU > 0 {
			rs[i].CPU = round1(rs[i].CPU * 100)
		}
	}
}

func kindOf(typ, tech, platform string) string {
	t := strings.ToLower(typ + " " + tech)
	switch {
	case strings.Contains(t, "docker") && (strings.Contains(t, "host") || strings.Contains(t, "runtime")):
		return "docker-host"
	case strings.Contains(t, "docker") || strings.Contains(t, "app-container") || strings.Contains(t, "podman"):
		return "docker"
	case typ == "node" || strings.Contains(t, "hypervisor"):
		return "node"
	case typ == "vm" || strings.Contains(t, "qemu") || strings.Contains(t, "virtual-machine"):
		return "vm"
	case strings.Contains(t, "system-container") || strings.Contains(t, "lxc"):
		return "lxc"
	case strings.Contains(t, "storage") || strings.Contains(t, "datastore") || strings.Contains(t, "pool"):
		return "storage"
	case strings.Contains(t, "pbs") || strings.Contains(t, "backup"):
		return "pbs"
	case strings.Contains(t, "host") || strings.Contains(t, "agent"):
		return "host"
	}
	if strings.EqualFold(platform, "docker") {
		return "docker"
	}
	return "other"
}

func kindOrder(k string) int {
	for i, v := range []string{"node", "host", "docker-host", "pbs", "vm", "lxc", "docker", "storage", "other"} {
		if v == k {
			return i
		}
	}
	return 99
}

func isUp(status string) bool {
	switch status {
	case "running", "online", "up", "healthy", "connected", "active", "available", "ok":
		return true
	}
	return strings.HasPrefix(status, "up ") || strings.HasPrefix(status, "running")
}

func list(m map[string]any, key string) []map[string]any {
	arr, _ := m[key].([]any)
	out := make([]map[string]any, 0, len(arr))
	for _, v := range arr {
		if mm, ok := v.(map[string]any); ok {
			out = append(out, mm)
		}
	}
	return out
}

func str(m map[string]any, keys ...string) string {
	for _, k := range keys {
		switch v := m[k].(type) {
		case string:
			if v != "" {
				return v
			}
		case float64:
			return fmt.Sprintf("%g", v)
		}
	}
	return ""
}

func num(m map[string]any, keys ...string) float64 {
	for _, k := range keys {
		if v, ok := m[k].(float64); ok {
			return v
		}
	}
	return 0
}

// sub reads obj[key][field] when obj[key] is an object, else a flat key (Proxmox-style).
func sub(m map[string]any, key, field, flat string) float64 {
	if o, ok := m[key].(map[string]any); ok {
		return num(o, field)
	}
	return num(m, flat)
}

func firstNonEmpty(v ...string) string {
	for _, s := range v {
		if s != "" {
			return s
		}
	}
	return ""
}

func round1(v float64) float64 { return float64(int64(v*10+0.5)) / 10 }

// Package pulse is the Pulse plugin for CasaDash: a summary of everything
// Pulse (rcourtman/Pulse) monitors: what is up, how busy the hosts are, and
// active alerts.
//
// It is built two ways: as WebAssembly (./wasm) for any CasaDash that
// installs it, and compiled into CasaDash itself as a native plugin.
package pulse

import (
	"embed"
	"fmt"
	"sort"
	"strings"

	"github.com/robogrikis/casadash-plugins/sdk"
)

// Files holds manifest.json, README.md and ui.html, for CasaDash's native build.
//
//go:embed manifest.json README.md ui.html
var Files embed.FS

var kindLabel = map[string]string{
	"node": "Nodes", "host": "Hosts", "docker-host": "Docker hosts", "pbs": "Backup",
	"vm": "VMs", "lxc": "LXC", "docker": "Containers", "storage": "Storage", "other": "Other",
}

var infraKinds = map[string]bool{"node": true, "host": true, "docker-host": true, "pbs": true}

// Run is one refresh (or action) of a widget.
func Run(in sdk.Input) (sdk.Output, error) {
	base := strings.TrimRight(in.String("url"), "/")
	headers := map[string]string{"Accept": "application/json"}
	if tok := in.String("token"); tok != "" {
		headers["X-API-Token"] = tok
	}
	resp, err := in.Fetch(sdk.Request{URL: base + "/api/state", Headers: headers, Insecure: in.Bool("insecure")})
	if err != nil {
		return sdk.Output{}, err
	}
	if resp.Status == 401 || resp.Status == 403 {
		return sdk.Output{}, fmt.Errorf("Pulse answered %d: check the API token and that it has the monitoring:read scope", resp.Status)
	}
	if !resp.OK() {
		return sdk.Output{}, sdk.HTTPError(resp)
	}
	d, err := ParseJSON([]byte(resp.Body))
	if err != nil {
		return sdk.Output{}, fmt.Errorf("Pulse's answer is not JSON (is the address right?)")
	}
	return render(d, base, in), nil
}

func render(d *Data, base string, in sdk.Input) sdk.Output {
	out := sdk.Output{Title: "Pulse", Link: base}
	// everything, for ui.html (tabs, show stopped, per-node disks)
	out.Data = map[string]any{"resources": d.Resources, "alerts": d.Alerts, "counts": d.Counts, "url": base}

	// stats: up/total per kind, in Pulse's usual order, then alerts
	kinds := make([]string, 0, len(d.Counts))
	for k := range d.Counts {
		kinds = append(kinds, k)
	}
	sort.Slice(kinds, func(i, j int) bool { return kindOrder(kinds[i]) < kindOrder(kinds[j]) })
	for _, k := range kinds {
		c := d.Counts[k]
		if len(out.Stats) == 10 {
			break
		}
		out.Stats = append(out.Stats, sdk.Stat{Label: kindLabel[k], Value: fmt.Sprintf("%d/%d", c.Up, c.Total)})
	}
	crit := 0
	for _, a := range d.Alerts {
		if a.Level == "critical" {
			crit++
		}
	}
	alerts := fmt.Sprint(len(d.Alerts))
	if crit > 0 {
		alerts = fmt.Sprintf("%d (%d critical)", len(d.Alerts), crit)
	}
	out.Stats = append(out.Stats, sdk.Stat{Label: "Alerts", Value: alerts})

	// meters: CPU and RAM of the hosts (nodes, agents, Docker hosts)
	for _, r := range d.Resources {
		if !infraKinds[r.Kind] || !r.Up || len(out.Meters) >= 20 {
			continue
		}
		if r.CPU >= 0 {
			out.Meters = append(out.Meters, sdk.Meter{Label: r.Name + " · CPU", Percent: r.CPU, Value: fmt.Sprintf("%.0f%%", r.CPU)})
		}
		if r.MemTotal > 0 || r.MemPct > 0 {
			out.Meters = append(out.Meters, sdk.Meter{Label: r.Name + " · RAM", Percent: r.MemPct, Value: memText(r)})
		}
	}

	// list: alerts first, then guests that are down, then the busiest guests
	limit := int(in.Number("count"))
	if limit <= 0 {
		limit = 8
	}
	for _, a := range d.Alerts {
		out.Items = append(out.Items, sdk.Item{Title: a.Message, Meta: a.Level + " · " + a.Resource})
	}
	var guests []Resource
	for _, r := range d.Resources {
		switch r.Kind {
		case "vm", "lxc", "docker":
			guests = append(guests, r)
		}
	}
	if in.Bool("showDown") {
		for _, r := range guests {
			if !r.Up {
				out.Items = append(out.Items, sdk.Item{Title: r.Name, Meta: orDash(r.Status) + " · " + kindLabel[r.Kind] + parentText(r)})
			}
		}
	}
	sort.SliceStable(guests, func(i, j int) bool { return guests[i].CPU > guests[j].CPU })
	for _, r := range guests {
		if !r.Up || r.CPU < 0 {
			continue
		}
		meta := fmt.Sprintf("CPU %.0f%%", r.CPU)
		if r.MemPct > 0 {
			meta += fmt.Sprintf(" · RAM %.0f%%", r.MemPct)
		}
		out.Items = append(out.Items, sdk.Item{Title: r.Name, Meta: meta + parentText(r)})
	}
	if len(out.Items) > limit {
		out.Items = out.Items[:limit]
	}
	return out
}

func memText(r Resource) string {
	if r.MemTotal > 0 {
		return fmt.Sprintf("%s / %s", bytes(r.MemUsed), bytes(r.MemTotal))
	}
	return fmt.Sprintf("%.0f%%", r.MemPct)
}

func parentText(r Resource) string {
	if r.Parent == "" {
		return ""
	}
	return " · on " + r.Parent
}

func orDash(s string) string {
	if s == "" {
		return "–"
	}
	return s
}

func bytes(v float64) string {
	units := []string{"B", "KB", "MB", "GB", "TB", "PB"}
	i := 0
	for v >= 1024 && i < len(units)-1 {
		v /= 1024
		i++
	}
	if i == 0 {
		return fmt.Sprintf("%.0f B", v)
	}
	return fmt.Sprintf("%.1f %s", v, units[i])
}

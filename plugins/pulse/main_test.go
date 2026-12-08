//go:build !wasip1

package main

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"github.com/robogrikis/casadash-plugins/sdk"
)

// Shape of current Pulse (StateFrontend): unified resources + activeAlerts.
const stateResources = `{
 "activeAlerts": [
   {"id":"a1","type":"cpu","level":"warning","resourceId":"r-ct","resourceName":"docker-lxc","message":"CPU at 91%","startTime":"2026-12-08T10:00:00Z"},
   {"id":"a2","type":"offline","level":"critical","resourceId":"r-vm2","resourceName":"windows","message":"Guest is down","summary":"windows is offline"}
 ],
 "resources": [
   {"id":"r-node","type":"node","name":"pve","displayName":"pve","status":"online",
    "cpu":{"current":23.4},"memory":{"current":64,"used":41000000000,"total":64000000000},"disk":{"current":38,"used":38,"total":100},"uptime":1209600},
   {"id":"r-vm","type":"vm","name":"home-assistant","parentId":"r-node","status":"running","cpu":{"current":4}},
   {"id":"r-vm2","type":"vm","name":"windows","parentId":"r-node","status":"stopped"},
   {"id":"r-ct","type":"system-container","name":"docker-lxc","parentName":"pve","status":"running","cpu":{"current":18},"memory":{"current":46}},
   {"id":"r-dh","type":"docker-host","name":"docker-lxc","status":"online","cpu":{"current":12.5}},
   {"id":"r-dc","type":"app-container","technology":"docker","name":"jellyfin","parentId":"r-dh","status":"running"},
   {"id":"r-st","type":"storage","name":"local-lvm","status":"available","disk":{"used":30,"total":120}},
   {"id":"r-img","type":"docker-image","name":"nginx:latest","parentId":"r-dh","status":"online","labels":{"maintainer":"x"}},
   {"id":"r-net","type":"docker-network","name":"bridge","parentId":"r-dh","status":"online"},
   {"id":"r-vol","type":"docker-volume","name":"data","parentId":"r-dh","status":"online"}
 ],
 "metrics": {"r-node": {"cpu": [{"t": 1, "v": 2}, {"t": 2, "v": 3}]}},
 "capabilityCatalog": {"anything": ["goes", 1, true]}
}`

func TestPulse(t *testing.T) {
	const token = "0123456789abcdef-test"
	sdk.FetchFunc = func(r sdk.Request) (sdk.Response, error) {
		if r.URL != "http://192.168.1.5:7655/api/state" || r.Headers["X-API-Token"] != token {
			return sdk.Response{Status: 401}, nil
		}
		return sdk.Response{Status: 200, Body: stateResources}, nil
	}
	out, err := sdk.Call(sdk.Input{Settings: map[string]any{"url": "http://192.168.1.5:7655/", "token": token, "showDown": true, "count": 5.0}})
	if err != nil || out.Error != "" {
		t.Fatalf("%+v %v", out, err)
	}
	stats := map[string]string{}
	for _, s := range out.Stats {
		stats[s.Label] = s.Value
	}
	if stats["Nodes"] != "1/1" || stats["VMs"] != "1/2" || stats["Containers"] != "1/1" || stats["Alerts"] != "2 (1 critical)" {
		t.Errorf("stats: %v", stats)
	}
	if len(out.Meters) != 3 || out.Meters[0].Label != "pve · CPU" || out.Meters[1].Value != "38.2 GB / 59.6 GB" {
		t.Errorf("meters: %+v", out.Meters)
	}
	if len(out.Items) != 5 || out.Items[0].Title != "windows is offline" || !strings.HasPrefix(out.Items[2].Meta, "stopped") {
		t.Errorf("items: %+v", out.Items)
	}

	out, _ = sdk.Call(sdk.Input{Settings: map[string]any{"url": "http://192.168.1.5:7655", "token": "wrong"}})
	if !strings.Contains(out.Error, "monitoring:read") {
		t.Errorf("auth error: %q", out.Error)
	}
}

// ParseJSON reads only some fields; it must give the same result as
// decoding everything, and skip Docker images, networks and volumes.
func TestParseJSONMatchesFull(t *testing.T) {
	var raw map[string]any
	if err := json.Unmarshal([]byte(stateResources), &raw); err != nil {
		t.Fatal(err)
	}
	full := Parse(raw)
	fast, err := ParseJSON([]byte(stateResources))
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(full, fast) {
		t.Errorf("fast parse differs:\nfull %+v\nfast %+v", full, fast)
	}
	if len(fast.Resources) != 7 || fast.Counts["docker"].Total != 1 {
		t.Errorf("images/networks/volumes counted: %d resources, %+v", len(fast.Resources), fast.Counts)
	}

	legacy := `{"nodes":[{"id":"n1","name":"pve","status":"online","cpu":0.2}],"vms":[{"id":"v1","name":"ha","status":"running"}]}`
	d, err := ParseJSON([]byte(legacy))
	if err != nil || d.Format != "legacy" || len(d.Resources) != 2 {
		t.Errorf("legacy: %+v %v", d, err)
	}
	if _, err := ParseJSON([]byte("<html>")); err == nil {
		t.Error("HTML accepted")
	}
}

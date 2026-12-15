//go:build !wasip1

package ps5

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/robogrikis/casadash-plugins/sdk"
)

// fakeLAN is a PS5 at 192.168.1.50 with a few services.
type fakeLAN struct {
	status int // DDP answer: 200 on, 620 rest mode, 0 no answer
	open   map[int]bool
	pages  map[int]string // port -> title, for web servers
	reqs   []sdk.LANRequest
	// ddpFields of the PS5's answer
	ddpFields map[string]string
}

func newFake() *fakeLAN {
	return &fakeLAN{status: 200,
		open:  map[int]bool{2121: true, 6969: true, 9021: true, 9180: true, 8080: true, 5555: true},
		pages: map[int]string{6969: "etaHEN", 9180: "PS5Upload", 8080: ""},
		ddpFields: map[string]string{"host-type": "PS5", "host-name": "PS5-living",
			"system-version": "09400004", "running-app-name": "Test Game"},
	}
}

func (f *fakeLAN) lan(r sdk.LANRequest) (sdk.LANResponse, error) {
	f.reqs = append(f.reqs, r)
	switch r.Op {
	case "ddp":
		if f.status == 0 {
			return sdk.LANResponse{}, nil
		}
		return sdk.LANResponse{Devices: []sdk.Device{
			{IP: "192.168.1.60", Status: 200, Fields: map[string]string{"host-type": "PS4", "host-name": "Old"}},
			{IP: "192.168.1.50", Status: f.status, Fields: f.ddpFields},
		}}, nil
	case "scan":
		var out []int
		ports := r.Ports
		for p := r.From; r.From > 0 && p <= r.To; p++ {
			ports = append(ports, p)
		}
		for _, p := range ports {
			if f.open[p] {
				out = append(out, p)
			}
		}
		return sdk.LANResponse{Open: out}, nil
	case "sniff":
		var pages []sdk.Page
		for _, p := range r.Ports {
			if t, ok := f.pages[p]; ok && f.open[p] {
				pages = append(pages, sdk.Page{Port: p, URL: "http://" + r.Host + ":" + itoa(p) + "/", Status: 200, Title: t})
			}
		}
		return sdk.LANResponse{Pages: pages}, nil
	}
	return sdk.LANResponse{}, nil
}

func itoa(n int) string { b, _ := json.Marshal(n); return string(b) }

func run(t *testing.T, f *fakeLAN, action string, settings map[string]any, state any) sdk.Output {
	t.Helper()
	sdk.LANFunc = f.lan
	t.Cleanup(func() { sdk.LANFunc = nil })
	in := sdk.Input{Settings: settings, Action: action}
	if state != nil {
		in.State, _ = json.Marshal(state)
	}
	out, err := sdk.Call(in)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func stat(out sdk.Output, label string) string {
	for _, s := range out.Stats {
		if s.Label == label {
			return s.Value
		}
	}
	return ""
}

// state decodes the output's state (it came through JSON).
func state(t *testing.T, out sdk.Output) State {
	t.Helper()
	b, _ := json.Marshal(out.State)
	var st State
	if err := json.Unmarshal(b, &st); err != nil {
		t.Fatal(err)
	}
	return st
}

func init() { sdk.Handle(Run) }

func TestScanAndRefresh(t *testing.T) {
	f := newFake()
	out := run(t, f, "", nil, nil)
	if out.Error != "" || out.Title != "PS5-living" || stat(out, "State") != "On" || stat(out, "Running") != "Test Game" || stat(out, "Firmware") != "9.40" {
		t.Fatalf("first refresh: %+v", out)
	}
	if len(out.Items) != 1 || !strings.Contains(out.Items[0].Title, "Scan") {
		t.Errorf("before a scan: %+v", out.Items)
	}

	out = run(t, f, "scan", map[string]any{"names": "8080=My tool"}, state(t, out))
	if out.Error != "" {
		t.Fatal(out.Error)
	}
	st := state(t, out)
	ports := map[int]Port{}
	for _, p := range st.Ports {
		ports[p.Port] = p
	}
	// web pages and known services kept, 5555 (open, not HTTP) hidden
	if len(ports) != 5 || !ports[6969].Web || ports[9021].Web || ports[2121].Web || !ports[8080].Web || ports[5555].Port != 0 {
		t.Errorf("ports: %+v", st.Ports)
	}
	if out.Title != "Found 3 web pages, 2 other, 1 hidden" {
		t.Errorf("scan message: %q", out.Title)
	}
	// the ELF loader, FTP and the PS5Upload helper never get an HTTP request
	for _, r := range f.reqs {
		if r.Op == "sniff" {
			for _, p := range r.Ports {
				if p == 9021 || p == 2121 || p == 9120 {
					t.Errorf("sniffed %d", p)
				}
			}
		}
		if r.Op == "scan" && (r.From != 1000 || r.To != 9999 || r.Host != "192.168.1.50") {
			t.Errorf("scan request: %+v", r)
		}
	}
	names := map[string]string{}
	for _, s := range out.Suggestions {
		names[s.Key] = s.Name + " " + s.URL
	}
	if len(out.Suggestions) != 3 || names["port:6969"] != "etaHEN http://192.168.1.50:6969/" || names["port:8080"] != "My tool http://192.168.1.50:8080/" || names["port:9180"] != "PS5Upload http://192.168.1.50:9180/" {
		t.Errorf("suggestions: %v", names)
	}

	// a refresh only checks the known ports
	f.reqs = nil
	f.open[6969] = false
	out = run(t, f, "", nil, st)
	for _, r := range f.reqs {
		if r.Op == "scan" && (r.From != 0 || len(r.Ports) != 5) {
			t.Errorf("refresh scanned: %+v", r)
		}
	}
	var web *sdk.Item
	for i, it := range out.Items {
		if it.Title == "etaHEN" {
			web = &out.Items[i]
		}
	}
	if web == nil || web.Link != "" || !strings.Contains(web.Meta, "not answering") {
		t.Errorf("down port: %+v", out.Items)
	}
	if len(state(t, out).Ports) != 5 {
		t.Error("a port that stopped answering was forgotten")
	}
}

func TestIgnoredAndDismissed(t *testing.T) {
	f := newFake()
	out := run(t, f, "scan", map[string]any{"ignore": "9021, 8080"}, nil)
	for _, p := range state(t, out).Ports {
		if p.Port == 9021 || p.Port == 8080 {
			t.Errorf("ignored port kept: %d", p.Port)
		}
	}
	for _, r := range f.reqs {
		if r.Op == "sniff" {
			for _, p := range r.Ports {
				if p == 8080 {
					t.Error("ignored port sniffed")
				}
			}
		}
	}
	// ignoring later drops a port that was found before
	st := State{IP: "192.168.1.50", Ports: []Port{{Port: 6969, Web: true, URL: "http://192.168.1.50:6969/", Title: "etaHEN"}, {Port: 9120}}}
	out = run(t, f, "", map[string]any{"ignore": "9120"}, st)
	if len(state(t, out).Ports) != 1 || len(out.Items) != 1 {
		t.Errorf("ignore after scan: %+v", out.Items)
	}
	// dismissed in Detected apps: not in the widget, still remembered
	sdk.LANFunc = f.lan
	defer func() { sdk.LANFunc = nil }()
	b, _ := json.Marshal(st)
	res, err := sdk.Call(sdk.Input{State: b, Dismissed: []string{"port:6969"}})
	if err != nil || len(res.Items) != 1 || res.Items[0].Title != "PS5Upload helper" || len(res.Suggestions) != 0 || len(state(t, res).Ports) != 2 {
		t.Errorf("dismissed: %+v %v", res, err)
	}
}

func TestFoundAddress(t *testing.T) {
	f := newFake()
	if out := run(t, f, "", nil, nil); out.Found["ip"] != "192.168.1.50" {
		t.Errorf("found address not offered: %+v", out.Found)
	}
	if out := run(t, f, "", map[string]any{"ip": "192.168.1.50"}, nil); out.Found != nil {
		t.Errorf("typed address offered again: %+v", out.Found)
	}
}

func TestShowSwitches(t *testing.T) {
	f := newFake()
	st := State{IP: "192.168.1.50", Ports: []Port{{Port: 6969, Web: true, URL: "http://192.168.1.50:6969/", Title: "etaHEN"}, {Port: 9021}}}
	out := run(t, f, "", map[string]any{"showState": false, "showFirmware": false, "webOnly": true}, st)
	if stat(out, "State") != "" || stat(out, "Firmware") != "" || stat(out, "Running") != "Test Game" || len(out.Items) != 1 || out.Items[0].Title != "etaHEN" {
		t.Errorf("switches: %+v", out)
	}
	out = run(t, f, "", map[string]any{"showList": false}, st)
	if len(out.Items) != 0 || len(out.Suggestions) != 1 {
		t.Errorf("list off: %+v", out)
	}
	// no game reported: no Running stat
	delete(f.ddpFields, "running-app-name")
	if out := run(t, f, "", nil, st); stat(out, "Running") != "" {
		t.Errorf("running without a game: %+v", out.Stats)
	}
}

func TestSuggestOff(t *testing.T) {
	f := newFake()
	st := State{IP: "192.168.1.50", Ports: []Port{{Port: 6969, Web: true, URL: "http://192.168.1.50:6969/", Title: "etaHEN"}}}
	if out := run(t, f, "", map[string]any{"suggest": false}, st); len(out.Suggestions) != 0 || out.Items[0].Link == "" {
		t.Errorf("suggest off: %+v", out)
	}
	if out := run(t, f, "", map[string]any{"suggest": true}, st); len(out.Suggestions) != 1 {
		t.Errorf("suggest on: %+v", out.Suggestions)
	}
}

func TestRestModeAndNotFound(t *testing.T) {
	f := newFake()
	st := State{IP: "192.168.1.50", Ports: []Port{{Port: 6969, Web: true, URL: "http://192.168.1.50:6969/", Title: "etaHEN"}}}
	f.status = 620
	out := run(t, f, "", nil, st)
	if stat(out, "State") != "Rest mode" || len(out.Items) != 1 || !strings.Contains(out.Items[0].Meta, "asleep") || out.Items[0].Link != "" {
		t.Errorf("rest mode: %+v", out)
	}
	for _, r := range f.reqs {
		if r.Op != "ddp" {
			t.Errorf("rest mode probed ports: %+v", r)
		}
	}
	if len(state(t, out).Ports) != 1 {
		t.Error("rest mode forgot the ports")
	}
	if out := run(t, f, "scan", nil, st); !strings.Contains(out.Error, "rest mode") {
		t.Errorf("scan in rest mode: %q", out.Error)
	}

	f.status = 0
	out = run(t, f, "", nil, st)
	if stat(out, "State") != "Not found" || !strings.Contains(out.Items[0].Title, "Remote Play") {
		t.Errorf("not found: %+v", out)
	}
	if out := run(t, f, "scan", nil, st); !strings.Contains(out.Error, "no PS5 found") {
		t.Errorf("scan without a PS5: %q", out.Error)
	}

	// with an address set, it works without DDP
	f.reqs = nil
	out = run(t, f, "", map[string]any{"ip": "192.168.1.50"}, st)
	if stat(out, "State") != "On" || out.Items[0].Link == "" {
		t.Errorf("fixed address: %+v", out)
	}
	if f.reqs[0].Op != "ddp" || f.reqs[0].Host != "192.168.1.50" {
		t.Errorf("DDP should go to the set address: %+v", f.reqs[0])
	}
}

func TestNewAddressForgetsPorts(t *testing.T) {
	f := newFake()
	st := State{IP: "192.168.1.99", Ports: []Port{{Port: 1234, Web: true}}}
	if got := state(t, run(t, f, "", nil, st)); got.IP != "192.168.1.50" || len(got.Ports) != 0 {
		t.Errorf("state: %+v", got)
	}
}

func TestLANRefused(t *testing.T) {
	out, err := sdk.Call(sdk.Input{}) // no LANFunc: like WebAssembly
	if err != nil || !strings.Contains(out.Error, "only for native") {
		t.Errorf("%+v %v", out, err)
	}
}

func TestHelpers(t *testing.T) {
	if got := shortTitle("Payload Manager v0.6.6 by PLK (abc1234, built at 2026-12-05)"); got != "Payload Manager v0.6.6 by PLK" {
		t.Errorf("short title: %q", got)
	}
	if got := shortTitle(strings.Repeat("x", 50)); len([]rune(got)) != 40 {
		t.Errorf("long title: %q", got)
	}
	if got := portSet("9120, 9295,,x 80"); len(got) != 3 || !got[9295] || !got[80] {
		t.Errorf("port set: %v", got)
	}
	if got := portNames(" 8080 = A , bad, 9000=B,=x"); len(got) != 2 || got[8080] != "A" || got[9000] != "B" {
		t.Errorf("names: %v", got)
	}
	for in, want := range map[string]string{"09400004": "9.40", "10000000": "10.00", "": "", "x": "", "abcd1234": "abcd1234"} {
		if got := firmware(in); got != want {
			t.Errorf("firmware(%q) = %q", in, got)
		}
	}
}

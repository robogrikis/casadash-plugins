// PS5 for CasaDash: finds a jailbroken PS5 on the local network, shows
// whether it is awake and what it is running, and suggests the homebrew web
// pages it serves (etaHEN, PS5Upload, ...) as app tiles.
//
// It finds the console with Sony's device discovery protocol (DDP, UDP port
// 9302), which the PS5 answers while Remote Play is enabled, or uses the
// address set in the widget. The Scan action checks TCP ports 1000–9999 on
// the PS5 and keeps the ports that answer HTTP (plus a few known homebrew
// services); normal refreshes only check those ports again.
//
// All network access goes through CasaDash's LAN operations (in.LAN), which
// only native plugins with the admin's permission may use. That is why this
// plugin is native only: there is no WebAssembly build.
package ps5

import (
	"embed"
	"fmt"
	"sort"
	"strconv"
	"strings"

	"github.com/robogrikis/casadash-plugins/sdk"
)

// Files holds manifest.json and README.md, for CasaDash's native build.
//
//go:embed manifest.json README.md
var Files embed.FS

// The scanned range: where PS5 homebrew services listen.
const (
	scanFrom = 1000
	scanTo   = 9999
	// CasaDash sniffs at most 32 ports per request.
	maxSniff = 32
)

// known homebrew services. web: serves a page (worth a tile). Ports that
// aren't web servers are never sent an HTTP request: the ELF loader, for
// one, would take the bytes as a program to run.
var known = map[int]struct {
	label string
	web   bool
}{
	9021: {"ELF loader", false},
	2121: {"FTP server", false},
	6969: {"Web UI", true},
	9120: {"PS5Upload helper", false},
	9180: {"PS5Upload web UI", true},
}

// Port is a service the last scan found.
type Port struct {
	Port  int    `json:"port"`
	Web   bool   `json:"web"`
	URL   string `json:"url,omitempty"`
	Title string `json:"title,omitempty"`
}

// State is what the plugin remembers between runs.
type State struct {
	IP    string `json:"ip,omitempty"`
	Name  string `json:"name,omitempty"`
	Ports []Port `json:"ports,omitempty"`
}

type console struct {
	ip     string
	found  bool // answered DDP
	awake  bool
	fields map[string]string
}

// Run is one refresh, or the Scan action.
func Run(in sdk.Input) (sdk.Output, error) {
	var st State
	if err := in.GetState(&st); err != nil {
		st = State{}
	}
	switch in.Action {
	case "", "scan":
	default:
		return sdk.Output{}, fmt.Errorf("unknown action %q", in.Action)
	}
	ignored := portSet(in.String("ignore"))
	kept := st.Ports[:0]
	for _, p := range st.Ports {
		if !ignored[p.Port] {
			kept = append(kept, p)
		}
	}
	st.Ports = kept
	c, err := find(in, st)
	if err != nil {
		return sdk.Output{}, err
	}
	if c.ip == "" {
		if in.Action == "scan" {
			return sdk.Output{}, fmt.Errorf("no PS5 found: turn on Remote Play on the PS5 (Settings → System → Remote Play), or set its address in the widget")
		}
		return show(in, st, c, nil, "No PS5 answered. It is off, or Remote Play is off on it (or set its address in the widget settings)."), nil
	}
	if st.IP != c.ip {
		st.Ports = nil // another console, or a new address: scan again
	}
	st.IP = c.ip
	if n := c.fields["host-name"]; n != "" {
		st.Name = n
	}
	if c.found && !c.awake {
		if in.Action == "scan" {
			return sdk.Output{}, fmt.Errorf("the PS5 is in rest mode: turn it on, then scan again")
		}
		return show(in, st, c, nil, ""), nil
	}

	if in.Action == "scan" {
		return scan(in, st, c, ignored)
	}
	up, err := recheck(in, &st)
	if err != nil {
		return sdk.Output{}, err
	}
	note := ""
	if len(st.Ports) == 0 {
		note = "Press Scan ports to look for the PS5's web pages."
	}
	return show(in, st, c, up, note), nil
}

// find locates the console: DDP to the set address, or a broadcast.
func find(in sdk.Input, st State) (console, error) {
	fixed := strings.TrimSpace(in.String("ip"))
	resp, err := in.LAN(sdk.LANRequest{Op: "ddp", Host: fixed})
	if err != nil {
		return console{}, err
	}
	var best *sdk.Device
	for i, d := range resp.Devices {
		if fixed != "" && d.IP != fixed {
			continue
		}
		if t := d.Fields["host-type"]; t != "" && !strings.EqualFold(t, "PS5") {
			continue // a PS4
		}
		if best == nil || d.IP == st.IP {
			best = &resp.Devices[i]
		}
	}
	if best == nil {
		// Remote Play off, or not reachable by broadcast: use the address
		// that was set (we can't tell rest mode from off then)
		return console{ip: fixed, fields: map[string]string{}}, nil
	}
	return console{ip: best.IP, found: true, awake: best.Awake(), fields: best.Fields}, nil
}

// scan looks at the whole range and keeps what answers HTTP or is known.
func scan(in sdk.Input, st State, c console, ignored map[int]bool) (sdk.Output, error) {
	resp, err := in.LAN(sdk.LANRequest{Op: "scan", Host: c.ip, From: scanFrom, To: scanTo})
	if err != nil {
		return sdk.Output{}, err
	}
	open := resp.Open[:0]
	for _, p := range resp.Open {
		if !ignored[p] {
			open = append(open, p)
		}
	}
	resp.Open = open
	var sniff, keep []int
	for _, p := range resp.Open {
		if k, ok := known[p]; ok && !k.web {
			keep = append(keep, p)
			continue
		}
		sniff = append(sniff, p)
	}
	// known web ports first, if there are more than CasaDash sniffs at once
	sort.SliceStable(sniff, func(i, j int) bool {
		_, a := known[sniff[i]]
		_, b := known[sniff[j]]
		return a && !b
	})
	skipped := 0
	if len(sniff) > maxSniff {
		skipped = len(sniff) - maxSniff
		sniff = sniff[:maxSniff]
	}
	pages := map[int]sdk.Page{}
	if len(sniff) > 0 {
		r, err := in.LAN(sdk.LANRequest{Op: "sniff", Host: c.ip, Ports: sniff})
		if err != nil {
			return sdk.Output{}, err
		}
		for _, pg := range r.Pages {
			pages[pg.Port] = pg
		}
	}
	st.Ports = nil
	for _, p := range keep {
		st.Ports = append(st.Ports, Port{Port: p})
	}
	for _, p := range sniff {
		if pg, ok := pages[p]; ok {
			st.Ports = append(st.Ports, Port{Port: p, Web: true, URL: pg.URL, Title: pg.Title})
		}
	}
	sort.Slice(st.Ports, func(i, j int) bool { return st.Ports[i].Port < st.Ports[j].Port })

	web := 0
	for _, p := range st.Ports {
		if p.Web {
			web++
		}
	}
	msg := fmt.Sprintf("Found %d web page%s, %d other", web, plural(web), len(st.Ports)-web)
	if hidden := len(resp.Open) - len(st.Ports) - skipped; hidden > 0 {
		msg += fmt.Sprintf(", %d hidden", hidden)
	}
	if skipped > 0 {
		msg += fmt.Sprintf(", %d not checked", skipped)
	}
	if resp.Partial {
		msg += " (stopped early: scan again)"
	}
	up := map[int]bool{}
	for _, p := range st.Ports {
		up[p.Port] = true
	}
	out := show(in, st, c, up, "")
	out.Title = msg
	return out, nil
}

// recheck asks the known ports again; it returns which answer now. Ports
// that don't answer stay remembered: the homebrew may just not be running.
func recheck(in sdk.Input, st *State) (map[int]bool, error) {
	up := map[int]bool{}
	if len(st.Ports) == 0 {
		return up, nil
	}
	var all, web []int
	for _, p := range st.Ports {
		all = append(all, p.Port)
	}
	resp, err := in.LAN(sdk.LANRequest{Op: "scan", Host: st.IP, Ports: all})
	if err != nil {
		return nil, err
	}
	open := map[int]bool{}
	for _, p := range resp.Open {
		open[p] = true
	}
	for _, p := range st.Ports {
		switch {
		case !open[p.Port]:
		case p.Web:
			web = append(web, p.Port)
		default:
			up[p.Port] = true
		}
	}
	if len(web) > maxSniff {
		web = web[:maxSniff]
	}
	if len(web) > 0 {
		r, err := in.LAN(sdk.LANRequest{Op: "sniff", Host: st.IP, Ports: web})
		if err != nil {
			return nil, err
		}
		for _, pg := range r.Pages {
			up[pg.Port] = true
			for i := range st.Ports {
				if st.Ports[i].Port == pg.Port {
					st.Ports[i].URL = pg.URL
					if pg.Title != "" {
						st.Ports[i].Title = pg.Title
					}
				}
			}
		}
	}
	return up, nil
}

// show builds the widget. up is nil when the ports weren't checked (rest
// mode, not found).
func show(in sdk.Input, st State, c console, up map[int]bool, note string) sdk.Output {
	names := portNames(in.String("names"))
	suggest := on(in, "suggest")
	state := "Not found"
	switch {
	case c.found && c.awake:
		state = "On"
	case c.found:
		state = "Rest mode"
	case c.ip != "" && len(up) > 0:
		state = "On"
	case c.ip != "":
		state = "Unknown" // no DDP answer: Remote Play off, or the PS5 is off
	}
	out := sdk.Output{Title: "PS5", State: st}
	if c.ip != "" && in.String("ip") == "" {
		// found by searching: offered in the widget settings to copy or keep
		out.Found = map[string]string{"ip": c.ip}
	}
	if st.Name != "" {
		out.Title = st.Name
	}
	if on(in, "showState") {
		out.Stats = append(out.Stats, sdk.Stat{Label: "State", Value: state})
	}
	// Few PS5s say what is running (none on recent firmware in our tests):
	// shown only when it does.
	if game := c.fields["running-app-name"]; game != "" {
		out.Stats = append(out.Stats, sdk.Stat{Label: "Running", Value: game})
	}
	if v := firmware(c.fields["system-version"]); v != "" && on(in, "showFirmware") {
		out.Stats = append(out.Stats, sdk.Stat{Label: "Firmware", Value: v})
	}
	showList, webOnly := on(in, "showList"), in.Bool("webOnly")
	if note != "" {
		out.Items = append(out.Items, sdk.Item{Title: note})
	}
	for _, p := range st.Ports {
		key := "port:" + strconv.Itoa(p.Port)
		if in.IsDismissed(key) {
			continue // dismissed in Detected apps: hidden here too
		}
		name := portName(p, names)
		meta := fmt.Sprintf(":%d", p.Port)
		if k, ok := known[p.Port]; ok && k.label != name {
			meta += " · " + k.label
		}
		it := sdk.Item{Title: name, Meta: meta}
		listed := showList && (p.Web || !webOnly)
		switch {
		case up == nil && c.found:
			it.Meta += " · asleep"
		case up == nil:
		case !up[p.Port]:
			it.Meta += " · not answering"
		case p.Web:
			it.Link = p.URL
		}
		if listed {
			out.Items = append(out.Items, it)
		}
		if suggest && p.Web && p.URL != "" {
			desc := "PS5 homebrew"
			if k, ok := known[p.Port]; ok {
				desc = "PS5 " + k.label
			}
			out.Suggestions = append(out.Suggestions, sdk.Suggestion{
				Key: key, Name: name, URL: p.URL, Icon: "mdi-sony-playstation", Description: desc,
			})
		}
	}
	return out
}

// on reads a switch that is on by default (also for widgets saved before
// the switch existed).
func on(in sdk.Input, key string) bool {
	if _, set := in.Settings[key]; !set {
		return true
	}
	return in.Bool(key)
}

// portName: the user's name, else the page title, else the known label.
func portName(p Port, names map[int]string) string {
	if n := names[p.Port]; n != "" {
		return n
	}
	if t := shortTitle(p.Title); t != "" {
		return t
	}
	if k, ok := known[p.Port]; ok {
		return k.label
	}
	return fmt.Sprintf("PS5 port %d", p.Port)
}

// shortTitle keeps a page title short enough for an app name: without
// "(build info)" and at most 40 characters.
func shortTitle(t string) string {
	if i := strings.Index(t, " ("); i > 0 {
		t = t[:i]
	}
	t = strings.TrimSpace(t)
	if r := []rune(t); len(r) > 40 {
		t = strings.TrimSpace(string(r[:39])) + "…"
	}
	return t
}

// portSet reads "9120, 9295".
func portSet(s string) map[int]bool {
	out := map[int]bool{}
	for _, f := range strings.FieldsFunc(s, func(r rune) bool { return r == ',' || r == ' ' }) {
		if p, err := strconv.Atoi(f); err == nil {
			out[p] = true
		}
	}
	return out
}

// portNames reads "8080=My tool, 9000=Other".
func portNames(s string) map[int]string {
	out := map[int]string{}
	for _, part := range strings.Split(s, ",") {
		k, v, ok := strings.Cut(part, "=")
		p, err := strconv.Atoi(strings.TrimSpace(k))
		if ok && err == nil && strings.TrimSpace(v) != "" {
			out[p] = strings.TrimSpace(v)
		}
	}
	return out
}

// firmware turns DDP's system-version ("09400004") into "9.40".
func firmware(v string) string {
	if len(v) < 4 {
		return ""
	}
	major, err := strconv.Atoi(v[:2])
	if err != nil {
		return v
	}
	if _, err := strconv.Atoi(v[2:4]); err != nil || major == 0 {
		return v
	}
	return fmt.Sprintf("%d.%s", major, v[2:4])
}

func plural(n int) string {
	if n == 1 {
		return ""
	}
	return "s"
}

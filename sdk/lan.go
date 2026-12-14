package sdk

import (
	"encoding/json"
	"errors"
	"fmt"
)

// LAN access: CasaDash searches the local network for the plugin. Only
// native plugins that declare "permissions": {"lan": true}, and only after
// the admin granted it, may use it; CasaDash refuses every other call. The
// plugin never gets a socket: it asks for one of these operations and
// CasaDash does the work, on private addresses only.
//
//	ddp    Sony's device discovery (PS5: UDP port 9302). Host empty = broadcast.
//	scan   TCP connect to Ports, or From..To, on one Host. Returns open ports.
//	sniff  HTTP GET / on Ports of one Host. Returns status and page title.
//
// See docs/plugins.md in the CasaDash repository for the limits.

// LANRequest is one LAN operation.
type LANRequest struct {
	Op    string `json:"op"`
	Host  string `json:"host,omitempty"`
	From  int    `json:"from,omitempty"`
	To    int    `json:"to,omitempty"`
	Ports []int  `json:"ports,omitempty"`
}

// LANResponse is its answer.
type LANResponse struct {
	Devices []Device `json:"devices,omitempty"` // ddp
	Open    []int    `json:"open,omitempty"`    // scan
	// Partial: the scan hit CasaDash's time cap; Open is what was found.
	Partial bool   `json:"partial,omitempty"`
	Pages   []Page `json:"pages,omitempty"` // sniff: only ports that answered HTTP
	Error   string `json:"error,omitempty"`
}

// Device is one answer to a DDP search.
type Device struct {
	IP string `json:"ip"`
	// Status is 200 when the console is on, 620 when it is in rest mode.
	Status int `json:"status"`
	// Fields are the reply's header lines: host-name, host-type,
	// system-version, running-app-name, running-app-titleid, ...
	Fields map[string]string `json:"fields,omitempty"`
}

// Awake reports a console that is on (not in rest mode).
func (d Device) Awake() bool { return d.Status == 200 }

// Page is a port that answered HTTP.
type Page struct {
	Port   int    `json:"port"`
	URL    string `json:"url"` // http(s)://host:port/
	Status int    `json:"status"`
	Title  string `json:"title,omitempty"`  // the page's <title>
	Server string `json:"server,omitempty"` // the Server header
}

var errLANNotNative = errors.New("LAN access is only for native plugins")

// LAN asks CasaDash for one LAN operation for this run.
func (in Input) LAN(req LANRequest) (LANResponse, error) {
	if in.lan != nil {
		return in.lan(req)
	}
	return lanDefault(req)
}

// lanVia sends a LAN request through a JSON transport.
func lanVia(impl func([]byte) []byte, req LANRequest) (LANResponse, error) {
	b, err := json.Marshal(req)
	if err != nil {
		return LANResponse{}, err
	}
	var resp LANResponse
	if err := json.Unmarshal(impl(b), &resp); err != nil {
		return LANResponse{}, fmt.Errorf("bad LAN answer from CasaDash: %w", err)
	}
	if resp.Error != "" {
		return resp, errors.New(resp.Error)
	}
	return resp, nil
}

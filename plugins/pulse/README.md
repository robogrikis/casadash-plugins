# Pulse

Shows what [Pulse](https://github.com/rcourtman/Pulse) monitors in one widget:

- **Counts**: how many nodes, VMs, LXC containers, Docker containers, ... are up.
- **Meters**: CPU and RAM of your Proxmox nodes, agent hosts and Docker hosts.
- **List**: active alerts first, then VMs and containers that are down, then the busiest guests.

The widget has its own view, like CasaDash's built-in Pulse widget: alerts, counts, meters for each host, and tabs for **VMs & LXC**, **Docker**, **Storage** and others, with a *stopped* toggle. Version 1.1 needs CasaDash 0.5 or newer.

## Setup

1. In Pulse open **Settings → Security → API tokens** and create a token with the **monitoring:read** scope. (Skip this if your Pulse has no login.)
2. In CasaDash: **Settings → Plugins → Install from a URL**, paste the manifest URL of this plugin, then **Add widget**.
3. **Pulse address**: e.g. `http://192.168.1.x:7655`. Use an address the CasaDash *server* can reach.
4. **API token**: paste the token. It stays on the CasaDash server and is only sent to the Pulse address.

The widget refreshes every 30 seconds.

## How it works

A code plugin (Go, compiled to WebAssembly). `main.go` asks Pulse's `/api/state` through CasaDash (the only address it may contact is the one you typed), `parse.go` understands current and older Pulse versions, and `render()` turns that into stats, meters and a list. `go test ./plugins/pulse/` runs it against a sample Pulse answer.

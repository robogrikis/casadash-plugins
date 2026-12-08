# Pulse

Shows what [Pulse](https://github.com/rcourtman/Pulse) monitors in one widget:

- **Counts**: how many nodes, VMs, LXC containers, Docker containers, ... are up.
- **Meters**: CPU and RAM of your Proxmox nodes, agent hosts and Docker hosts.
- **List**: active alerts first, then VMs and containers that are down, then the busiest guests.

The widget has its own view, like CasaDash's built-in Pulse widget: alerts, counts, meters for each host, and tabs for **VMs & LXC**, **Docker**, **Storage** and others, with a *stopped* toggle. It is a **Native** plugin: CasaDash 0.6 and newer have it compiled in rather than sandboxed, so it is fast even on a 1-core LXC, and its updates come with CasaDash. The WebAssembly build in `dist/` is for CasaDash 0.5.

## Setup

1. In Pulse open **Settings → Security → API tokens** and create a token with the **monitoring:read** scope. (Skip this if your Pulse has no login.)
2. In CasaDash: **Settings → Plugins**, find **Pulse** under casadash-plugins, **Install** (no download needed on CasaDash 0.8 and newer; 0.6 and 0.7 have it installed already), then **Add widget**. On CasaDash 0.5, use **Install from a URL** with this plugin's manifest URL.
3. **Pulse address**: e.g. `http://192.168.1.x:7655`. Use an address the CasaDash *server* can reach.
4. **API token**: paste the token. It stays on the CasaDash server and is only sent to the Pulse address.

The widget refreshes every 30 seconds.

## How it works

A Go plugin, built into CasaDash natively and also compiled to WebAssembly (`wasm/main.go`) for older versions. `pulse.go` asks Pulse's `/api/state` through CasaDash (the only address it may contact is the one you typed), `parse.go` understands current and older Pulse versions, and `render()` turns that into stats, meters and a list. `go test ./plugins/pulse/` runs it against a sample Pulse answer.

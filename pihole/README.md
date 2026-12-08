# Pi-hole

Shows today's numbers from **Pi-hole v6**: queries, blocked requests (and the share blocked), active clients and how many domains are on your blocklists. Add one widget per Pi-hole if you run two.

## Setup

1. In Pi-hole open **Settings → Web interface / API** (switch to *Expert* mode if you don't see it) and click **Configure app password**. Copy the password it shows. An app password is better than your login password: you can replace it any time without changing your login.
2. In CasaDash: **Settings → Plugins**, find **Pi-hole** under casadash-plugins, **Install**, then **Add widget**. (CasaDash 0.8 and newer have it built in, so installing needs no download. On older versions it installs from this repository as a Sandboxed plugin.)
3. **Pi-hole address**: e.g. `http://192.168.1.x` (without `/admin`).
4. **App password**: paste it. It stays on the CasaDash server and is only sent to the Pi-hole address.

## Pause and resume

The widget has two buttons, **Pause 5 min** and **Resume**, which turn ad blocking off for five minutes or back on. Only the CasaDash admin sees them, and CasaDash asks before it does anything. The *Blocking* number shows the current state. Version 1.1 needs CasaDash 0.5 or newer.

## How it works

Pi-hole v6 needs a login before it answers, which a Light plugin can't do. This plugin logs in (`POST /api/auth`), reads `/api/stats/summary` and `/api/dns/blocking` (or changes blocking, for the buttons), and logs out again, because Pi-hole only keeps a limited number of sessions. Pi-hole v5 is not supported.

It is a Go package (`pihole.go`), compiled into CasaDash 0.8 and newer as a Native plugin (fast, and no WebAssembly sandbox in memory; its updates come with CasaDash), and also built as WebAssembly (`wasm/main.go`) for older versions.

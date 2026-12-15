# PS5

For a **jailbroken PS5** on your home network. The widget shows whether the PS5 is on or in rest mode and its firmware. It also finds the web pages your homebrew serves (etaHEN, PS5Upload, …) and offers them as apps, so you can put them on your dashboard with one click.

It is a **Native** plugin: it is part of CasaDash 0.9 and newer and installs without a download. It does nothing until you install it.

## What it does on your network

This plugin is the first one that searches your local network, so CasaDash asks you before installing it. It can only:

- **Look for the PS5.** It sends Sony's "who is there?" message (the one the PS Remote Play app uses) to UDP port 9302 on your network, or only to the address you set.
- **Check ports, only when you press *Scan ports*.** CasaDash tries to connect to ports 1000–9999 on the PS5 only, briefly and 200 at a time (it takes 5–15 seconds, at most 20). It opens and closes each connection and sends nothing.
- **Read page titles.** For each open port it asks for the page (`GET /`) and keeps the title. It never sends this to the ELF loader (9021), FTP (2121) or PS5Upload helper (9120) ports, which aren't web servers.
- On normal refreshes (every minute) it only checks the ports the last scan found.

CasaDash enforces this, not the plugin: it only reaches private addresses (192.168.x.x, 10.x.x.x, 172.16–31.x.x), only the PS5 it found or the address you typed, with a limited number of checks per run. Nothing leaves your network.

## Setup

1. On the PS5: **Settings → System → Remote Play → Enable Remote Play** (on). The PS5 only answers the search while this is on. Without it, set the PS5's address in the widget instead (step 4).
2. In CasaDash: **Settings → Plugins**, find **PS5** under *casadash-plugins* and press **Install**. Read the question about your local network, and confirm.
3. Press **Add widget**, then **Add widget** again. Nothing to fill in.
4. Optional settings:
   - **PS5 address**, e.g. `192.168.1.x`: optional. Left empty, CasaDash finds the PS5 by itself and follows it if your router gives it a new address; press **Test** to see the address it found, with **Copy** and **Use it**. Type it (or press *Use it* and Save) if the PS5 isn't found: CasaDash in Docker (a container usually can't search the whole network), Remote Play off, or a firewall. A typed address only makes sense if your router always gives the PS5 the same one.
   - **Ignored ports**, e.g. `9120, 9295`: ports to leave out entirely. They aren't listed or suggested, and the scan skips them.
   - **Port names**: your own names, e.g. `8080=My tool, 9000=Other`.
   - **Suggest found pages as apps** (on): turn it off if you only want the links in the widget.
   - **Show whether it is on**, **Show the firmware version**, **Show the services list** (all on), **List only web pages** (off): pick what the widget shows.
5. Start your homebrew on the PS5, then press **Scan ports** on the widget (only you, logged in, see the button) and confirm. Don't want the widget on your dashboard? Switch it off in Settings → Plugins: **Scan ports** is also next to **Test** in its settings, and what it finds still shows in *Detected apps*.
6. The widget lists what it found, with a link to each web page. Below the list, **N found apps to add →** opens *Detected apps* (the panel that also lists Docker's suggestions; its header button looks like a box). Press **+** on one to add it as an app: the app editor opens with its address filled in, and you can rename it there. Press **×** to stop suggesting one; it then disappears from the widget too. To get dismissed ones back, press *Show N dismissed again* in that panel.

## What the widget shows

| | |
|---|---|
| **State** | *On*, *Rest mode*, *Not found*, or *Unknown* (you set an address but Remote Play is off, so the PS5 can't say) |
| **Running** | The game that is open, only if the PS5 says so (most don't, recent firmware included) |
| **Firmware** | The system software version |
| **List** | Each service from the last scan, with a link when it is a web page that answers now. In rest mode they show as *asleep* instead of disappearing. |

Known ports get a name: 9021 ELF loader, 2121 FTP server, 6969 Web UI, 9120 PS5Upload helper, 9180 PS5Upload web UI. Other web pages are named after their page title. Ports that are open but don't answer as a web page are hidden.

## Good to know

- The scan only finds what is running when you scan. Start your homebrew first, and scan again after you add something new. A port that stops answering stays listed as *not answering* until the next scan.
- If the PS5 gets a new address, the plugin notices and forgets the old ports: press **Scan ports** again.
- PS4 consoles are ignored.

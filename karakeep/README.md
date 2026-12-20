# Karakeep

Shows your [Karakeep](https://karakeep.app) bookmarks on the dashboard:

- **numbers**: bookmarks in total, saved this week, lists and tags;
- **the newest bookmarks**: from all bookmarks, only those not archived, your favourites, the archive, or one list. Each shows its title, the site (or *Note*, *PDF*, *Image*) and how long ago you saved it.

Clicking a bookmark opens the saved page, or, if you prefer, the bookmark in Karakeep. Notes and files always open in Karakeep.

The widget only reads. It never adds, changes or deletes bookmarks.

## Setup

1. **Create an API key in Karakeep**: open Karakeep → your avatar → **Settings → API Keys → New API key**, give it a name like `CasaDash`, and copy the key (Karakeep shows it only once).
2. In CasaDash: **Settings → Plugins → Karakeep → Install**, then **Add widget**.
3. Fill in:
   - **Karakeep address**: the address you open Karakeep with, e.g. `http://192.168.1.x:3000` (without `/api`).
   - **API key**: the key from step 1.
4. Optional:
   - **Show**: numbers and bookmarks (default), only bookmarks, or only numbers. Want both side by side? Add two widgets.
   - **Bookmarks from**: all, not archived, favourites, archive, or *One list*; for a list, type its **List name** as Karakeep shows it (the emoji is optional). A name Karakeep doesn't know shows the names it has.
   - **Bookmarks shown**: 1 to 30 (default 8).
   - **Clicking a bookmark opens**: the saved page (default) or the bookmark in Karakeep.

The widget refreshes every 10 minutes.

## Good to know

- **Keep it private if your bookmarks are personal.** Visitors who aren't logged in see the widget if it is on a public page and not marked private: bookmark titles, sites and links.
- **The API key can do everything your Karakeep account can**, including deleting bookmarks: Karakeep keys have no read-only mode. CasaDash keeps it as a secret setting (masked in the editor, never sent to browsers, left out of backups) and this plugin only sends `GET` requests. You can revoke the key in Karakeep at any time.
- **Self-signed certificate?** Tick *Accept self-signed certificates*.
- A bookmark Karakeep hasn't fetched yet shows its address until its title arrives.

## How it works

A Native plugin: its Go code is compiled into CasaDash, so it runs at full speed and installs without a download (a CasaDash without it built in installs the same code as WebAssembly and runs it in the sandbox). Each refresh it makes at most three requests to your Karakeep: the numbers (`/api/v1/users/me/stats`), the lists (only for *One list*, to find it by name) and the newest bookmarks, without their page text. It can only contact the Karakeep address typed into its settings (CasaDash checks that for native plugins too), and the key is sent only there, as the `Authorization` header. Nothing else is stored or sent anywhere. The code is `karakeep.go` in this folder.

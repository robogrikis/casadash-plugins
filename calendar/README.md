# Calendar

Shows what's coming up, in one list sorted by date:

- events from up to two **iCal calendars** (Nextcloud, Google, Outlook, iCloud, a holiday calendar, ...), repeating events included;
- upcoming **episodes** from Sonarr, **movie releases** from Radarr (in cinemas, digital, on disc) and **albums** from Lidarr.

Use any mix: just a calendar, just Sonarr and Radarr, or all of them. Each entry links to the event's page or to the show, movie or album in your *arr.

## Setup

1. In CasaDash: **Settings → Plugins → Calendar → Install**, then **Add widget**.
2. Fill in what you use, and leave the rest empty:
   - **Calendar address (iCal)**: the calendar's `.ics` address.
     - *Nextcloud*: Calendar → the **⋯** next to a calendar → **Copy subscription link**.
     - *Google*: Calendar settings → your calendar → **Secret address in iCal format**.
     - *Outlook*: Settings → Calendar → Shared calendars → **Publish a calendar** → the ICS link.
     - An address that starts with `webcal://` works with `https://` instead.
   - **Sonarr / Radarr / Lidarr address**: e.g. `http://192.168.1.x:8989` (add the URL base if you set one), and its **API key** from *Settings → General → Security*.
3. Optional: **Days ahead** (default 14), **Most entries shown** (default 12), **Time zone** (e.g. `Europe/Berlin`; empty uses the CasaDash server's) and **12- or 24-hour clock**.

The list refreshes every 10 minutes.

## Good to know

- **Keep it private if your calendar is personal.** Visitors who aren't logged in see the widget if it is on a public page and not marked private: event titles, and the links to your *arr pages.
- **A secret calendar address is like a password.** Google's and others' secret addresses let anyone with them read the calendar. CasaDash keeps the address on the server and never shows it to visitors, but it is an ordinary setting, so it is in CasaDash backups. The API keys are secret settings: masked in the editor and left out of backups.
- **Repeating events**: daily, weekly, monthly and yearly repeats are shown, with their exceptions and moved dates (for example "every second Tuesday", "the last Friday of the month", "Tuesdays and Thursdays"). A few rarely used rules (like "the last weekday of the month") show only their first date.
- **Self-signed certificate?** Tick *Accept self-signed certificates*.
- Events that ended earlier today are left out; all-day events stay all day.

## How it works

A Sandboxed plugin: Go compiled to WebAssembly, run in CasaDash's sandbox. Each refresh it reads each calendar address once and asks each *arr for its calendar once (at most five requests). It can only contact the addresses typed into its settings, and the API keys are sent only as the `X-Api-Key` header to their own *arr. Nothing else is stored or sent anywhere. The code is in this folder: `main.go`, `ical.go` (the iCal reader) and `arr.go`.

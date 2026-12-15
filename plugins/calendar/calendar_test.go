//go:build !wasip1

package main

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/robogrikis/casadash-plugins/sdk"
)

// now: Monday 15 December 2026, 10:00 in Berlin.
var berlin, _ = time.LoadLocation("Europe/Berlin")
var now = time.Date(2026, 12, 15, 10, 0, 0, 0, berlin)

const ics = "BEGIN:VCALENDAR\r\nVERSION:2.0\r\n" +
	// a plain timed event, in another zone
	"BEGIN:VEVENT\r\nUID:a\r\nSUMMARY:Call with\\, Sam\r\nDTSTART;TZID=America/New_York:20261216T120000\r\nDTEND;TZID=America/New_York:20261216T130000\r\nURL:https://example.com/call\r\nEND:VEVENT\r\n" +
	// all day, folded summary
	"BEGIN:VEVENT\r\nUID:b\r\nSUMMARY:Renew the \r\n domain\r\nDTSTART;VALUE=DATE:20261215\r\nDTEND;VALUE=DATE:20261216\r\nEND:VEVENT\r\n" +
	// several days, started before today
	"BEGIN:VEVENT\r\nUID:c\r\nSUMMARY:Holiday\r\nDTSTART;VALUE=DATE:20261213\r\nDTEND;VALUE=DATE:20261218\r\nEND:VEVENT\r\n" +
	// weekly on Tue and Thu since 2025, one skipped, one moved
	"BEGIN:VEVENT\r\nUID:d\r\nSUMMARY:Gym\r\nDTSTART;TZID=Europe/Berlin:20250107T180000\r\nDURATION:PT1H\r\nRRULE:FREQ=WEEKLY;BYDAY=TU,TH\r\nEXDATE;TZID=Europe/Berlin:20261217T180000\r\nBEGIN:VALARM\r\nSUMMARY:not this\r\nEND:VALARM\r\nEND:VEVENT\r\n" +
	"BEGIN:VEVENT\r\nUID:d\r\nSUMMARY:Gym (moved)\r\nRECURRENCE-ID;TZID=Europe/Berlin:20261222T180000\r\nDTSTART;TZID=Europe/Berlin:20261222T200000\r\nDTEND;TZID=Europe/Berlin:20261222T210000\r\nEND:VEVENT\r\n" +
	// yearly birthday, monthly second Tuesday, last Friday
	"BEGIN:VEVENT\r\nUID:e\r\nSUMMARY:Birthday\r\nDTSTART;VALUE=DATE:19900120\r\nRRULE:FREQ=YEARLY\r\nEND:VEVENT\r\n" +
	"BEGIN:VEVENT\r\nUID:f\r\nSUMMARY:Meetup\r\nDTSTART:20260113T180000Z\r\nRRULE:FREQ=MONTHLY;BYDAY=2TU\r\nEND:VEVENT\r\n" +
	"BEGIN:VEVENT\r\nUID:g\r\nSUMMARY:Payday\r\nDTSTART;VALUE=DATE:20260130\r\nRRULE:FREQ=MONTHLY;BYDAY=-1FR;COUNT=100\r\nEND:VEVENT\r\n" +
	// ended, cancelled, finished by COUNT and UNTIL, past
	"BEGIN:VEVENT\r\nUID:h\r\nSUMMARY:Cancelled\r\nSTATUS:CANCELLED\r\nDTSTART:20261216T090000Z\r\nEND:VEVENT\r\n" +
	"BEGIN:VEVENT\r\nUID:i\r\nSUMMARY:Short series\r\nDTSTART:20261201T090000Z\r\nRRULE:FREQ=DAILY;COUNT=3\r\nEND:VEVENT\r\n" +
	"BEGIN:VEVENT\r\nUID:j\r\nSUMMARY:Until\r\nDTSTART:20261201T080000Z\r\nRRULE:FREQ=DAILY;UNTIL=20261215\r\nEND:VEVENT\r\n" +
	"BEGIN:VEVENT\r\nUID:k\r\nSUMMARY:Last week\r\nDTSTART:20261208T090000Z\r\nEND:VEVENT\r\n" +
	// a rule this plugin doesn't understand: only the first date
	"BEGIN:VEVENT\r\nUID:l\r\nSUMMARY:Odd rule\r\nDTSTART:20261220T090000Z\r\nRRULE:FREQ=MONTHLY;BYSETPOS=-1;BYDAY=MO,TU\r\nEND:VEVENT\r\n" +
	"BEGIN:VEVENT\r\nUID:m\r\nSUMMARY:<b>Not a link</b>\r\nURL:javascript:alert(1)\r\nDTSTART:20261228T090000Z\r\nEND:VEVENT\r\n" +
	"END:VCALENDAR\r\n"

// fake answers for the plugin's requests, and what it asked for
func fake(t *testing.T, answers map[string]sdk.Response) *[]sdk.Request {
	t.Helper()
	var got []sdk.Request
	sdk.FetchFunc = func(r sdk.Request) (sdk.Response, error) {
		got = append(got, r)
		for prefix, a := range answers {
			if strings.HasPrefix(r.URL, prefix) {
				return a, nil
			}
		}
		return sdk.Response{}, errors.New("host not allowed")
	}
	return &got
}

func call(t *testing.T, settings map[string]any) sdk.Output {
	t.Helper()
	out, err := sdk.Call(sdk.Input{Settings: settings, Now: now})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func lines(out sdk.Output) string {
	var b strings.Builder
	for _, it := range out.Items {
		b.WriteString(it.Meta + " | " + it.Title + "\n")
	}
	return b.String()
}

func TestICal(t *testing.T) {
	fake(t, map[string]sdk.Response{"https://cal.example.com/": {Status: 200, Body: ics}})
	out := call(t, map[string]any{"ical": "https://cal.example.com/me.ics", "days": 14.0, "max": 50.0, "timezone": "Europe/Berlin"})
	if out.Error != "" {
		t.Fatal(out.Error)
	}
	// "Until" was at 09:00 today (UNTIL as a date includes that day): over, so not shown;
	// Gym on Thu 17 is an EXDATE, its 22 Dec one moved to 20:00
	want := `Until Thu 17 Dec | Holiday
Today, all day | Renew the domain
Today 18:00 | Gym
Tomorrow 18:00 | Call with, Sam
Sun 20 Dec 10:00 | Odd rule
Tue 22 Dec 20:00 | Gym (moved)
Thu 24 Dec 18:00 | Gym
Fri 25 Dec, all day | Payday
Mon 28 Dec 10:00 | <b>Not a link</b>
`
	if got := lines(out); got != want {
		t.Fatalf("got\n%s\nwant\n%s", got, want)
	}
	if out.Items[3].Link != "https://example.com/call" || out.Items[8].Link != "" {
		t.Fatalf("links: %+v", out.Items)
	}

	// further ahead: the birthday, January's meetup (19:00 Berlin), the odd rule once
	out = call(t, map[string]any{"ical": "https://cal.example.com/me.ics", "days": 50.0, "max": 50.0, "clock": "12h"})
	got := lines(out)
	for _, w := range []string{"Wed 20 Jan, all day | Birthday", "Tue 12 Jan 7:00 PM | Meetup", "Sun 20 Dec 10:00 AM | Odd rule", "Fri 29 Jan, all day | Payday"} {
		if !strings.Contains(got, w) {
			t.Errorf("missing %q in\n%s", w, got)
		}
	}
	for _, no := range []string{"not this", "Cancelled", "Short series", "| Until", "Last week", "Thu 17 Dec 6:00 PM | Gym", "Tue 22 Dec 6:00 PM | Gym"} {
		if strings.Contains(got, no) {
			t.Errorf("shows %q:\n%s", no, got)
		}
	}
	if strings.Count(got, "Odd rule") != 1 {
		t.Errorf("odd rule repeated:\n%s", got)
	}
	// "max" limits the list
	if out = call(t, map[string]any{"ical": "https://cal.example.com/me.ics", "max": 3.0}); len(out.Items) != 3 {
		t.Fatalf("max: %d", len(out.Items))
	}
}

func TestArrs(t *testing.T) {
	got := fake(t, map[string]sdk.Response{
		"http://192.168.1.10:8989/api/v3/calendar": {Status: 200, Body: `[
			{"title":"Pilot","seasonNumber":1,"episodeNumber":1,"airDateUtc":"2026-12-16T02:00:00Z","hasFile":false,"series":{"title":"Some Show","titleSlug":"some-show"}},
			{"title":"TBA","seasonNumber":2,"episodeNumber":10,"airDateUtc":"2026-12-15T20:00:00Z","hasFile":true,"series":{"title":"Other Show","titleSlug":"other-show"}}]`},
		"http://192.168.1.11:7878/api/v3/calendar": {Status: 200, Body: `[
			{"title":"A Movie","inCinemas":"2026-11-01T00:00:00Z","digitalRelease":"2026-12-18T00:00:00Z","physicalRelease":"2027-02-01T00:00:00Z","titleSlug":"123"}]`},
		"http://192.168.1.12:8686/api/v1/calendar": {Status: 200, Body: `[{"title":"New Album","releaseDate":"2026-12-19T00:00:00Z","foreignAlbumId":"abc","artist":{"artistName":"A Band"}}]`},
	})
	out := call(t, map[string]any{
		"sonarr": "http://192.168.1.10:8989/", "sonarrKey": "0123456789abcdef-test",
		"radarr": "http://192.168.1.11:7878", "radarrKey": "0123456789abcdef-test",
		"lidarr": "http://192.168.1.12:8686", "lidarrKey": "0123456789abcdef-test",
		"timezone": "Europe/Berlin",
	})
	want := `Today 21:00 · downloaded | Other Show S02E10
Tomorrow 03:00 | Some Show S01E01 · Pilot
Fri 18 Dec, all day · digital release | A Movie
Sat 19 Dec, all day · album | A Band – New Album
`
	if l := lines(out); l != want {
		t.Fatalf("got\n%s\nwant\n%s", l, want)
	}
	if out.Items[1].Link != "http://192.168.1.10:8989/series/some-show" || out.Items[2].Link != "http://192.168.1.11:7878/movie/123" {
		t.Fatalf("links: %+v", out.Items)
	}
	// one request each; the key only in the header, never in the address
	if len(*got) != 3 {
		t.Fatalf("%d requests", len(*got))
	}
	for _, r := range *got {
		if r.Headers["X-Api-Key"] != "0123456789abcdef-test" || strings.Contains(r.URL, "0123456789abcdef-test") {
			t.Fatalf("request: %+v", r)
		}
		if !strings.Contains(r.URL, "start=2026-12-14T23%3A00%3A00Z") || !strings.Contains(r.URL, "end=2026-12-28T23%3A00%3A00Z") {
			t.Fatalf("window: %s", r.URL)
		}
	}
}

func TestProblems(t *testing.T) {
	fake(t, map[string]sdk.Response{
		"https://cal.example.com/":  {Status: 200, Body: ics},
		"https://html.example.com/": {Status: 200, Body: "<html>login</html>"},
		"http://192.168.1.10:8989/": {Status: 401, Body: "Unauthorized"},
		"http://192.168.1.11:7878/": {Status: 404, Body: "<!DOCTYPE html><html>a long page</html>"},
	})
	// nothing set up
	if out, _ := sdk.Call(sdk.Input{Settings: map[string]any{}, Now: now}); !strings.Contains(out.Error, "add a calendar address") {
		t.Fatalf("empty: %+v", out)
	}
	// every source fails: an error
	out, _ := sdk.Call(sdk.Input{Settings: map[string]any{"ical": "https://html.example.com/x", "sonarr": "http://192.168.1.10:8989", "sonarrKey": "0123456789abcdef-test"}, Now: now})
	if !strings.Contains(out.Error, "isn't") && !strings.Contains(out.Error, "doesn't return an iCal") || !strings.Contains(out.Error, "check the API key") {
		t.Fatalf("all failed: %+v", out)
	}
	// one fails: the rest is shown, with a line about the problem
	out = call(t, map[string]any{"ical": "https://cal.example.com/me.ics", "sonarr": "http://192.168.1.10:8989"})
	if out.Error != "" || !strings.HasPrefix(out.Items[0].Title, "Couldn't read Sonarr: the API key is missing") || len(out.Items) < 3 {
		t.Fatalf("partial: %+v", out)
	}
	// a wrong address: a short error, not the page
	out = call(t, map[string]any{"ical": "https://cal.example.com/me.ics", "radarr": "http://192.168.1.11:7878", "radarrKey": "0123456789abcdef-test"})
	if out.Items[0].Title != "Couldn't read Radarr: HTTP 404: check the address (add the URL base if you set one)" {
		t.Fatalf("404: %+v", out.Items[0])
	}
	// a bad time zone
	if out, _ := sdk.Call(sdk.Input{Settings: map[string]any{"ical": "https://cal.example.com/me.ics", "timezone": "Mars/Base"}, Now: now}); !strings.Contains(out.Error, "unknown time zone") {
		t.Fatalf("zone: %+v", out)
	}
	// nothing coming up
	fake(t, map[string]sdk.Response{"https://cal.example.com/": {Status: 200, Body: "BEGIN:VCALENDAR\r\nEND:VCALENDAR\r\n"}})
	if out = call(t, map[string]any{"ical": "https://cal.example.com/me.ics", "days": 7.0}); out.Items[0].Title != "Nothing in the next 7 days" {
		t.Fatalf("empty calendar: %+v", out)
	}
}

func TestDuration(t *testing.T) {
	for in, want := range map[string]time.Duration{"PT1H30M": 90 * time.Minute, "P2D": 48 * time.Hour, "P1W": 7 * 24 * time.Hour, "-PT15M": -15 * time.Minute} {
		if d, ok := parseDuration(in); !ok || d != want {
			t.Errorf("%s: %v %v", in, d, ok)
		}
	}
	if _, ok := parseDuration("1 hour"); ok {
		t.Error("accepted 1 hour")
	}
}

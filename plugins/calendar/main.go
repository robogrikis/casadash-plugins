// The Calendar plugin: upcoming events from iCal calendars and from
// Sonarr, Radarr and Lidarr, in one list sorted by date.
//
// It contacts only the addresses typed into its settings (CasaDash
// enforces that), at most five requests a run, and keeps the *arr API
// keys in secret settings, sent only as the X-Api-Key header to their
// own *arr.
package main

import (
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"
	_ "time/tzdata" // the sandbox has no zone files: iCal TZIDs need them

	"github.com/robogrikis/casadash-plugins/sdk"
)

func init() { sdk.Handle(run) }

// main is not called: CasaDash loads the module as a library (c-shared).
func main() {}

// event: one entry of the list.
type event struct {
	Title  string
	Start  time.Time // in the display zone; midnight for all-day
	End    time.Time // exclusive; zero = none
	AllDay bool
	Note   string // e.g. "Digital release", "downloaded"
	Link   string
}

func run(in sdk.Input) (sdk.Output, error) {
	loc := in.Now.Location()
	if tz := strings.TrimSpace(in.String("timezone")); tz != "" {
		l, err := time.LoadLocation(tz)
		if err != nil {
			return sdk.Output{}, fmt.Errorf("unknown time zone %q: use a name like Europe/Berlin", tz)
		}
		loc = l
	}
	now := in.Now.In(loc)
	days := int(in.Number("days"))
	if days < 1 || days > 90 {
		days = 14
	}
	limit := int(in.Number("max"))
	if limit < 1 || limit > 50 {
		limit = 12
	}
	from := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, loc)
	to := from.AddDate(0, 0, days)
	insecure := in.Bool("insecure")

	var events []event
	var problems []string
	sources := 0
	for _, key := range []string{"ical", "ical2"} {
		u := strings.TrimSpace(in.String(key))
		if u == "" {
			continue
		}
		sources++
		evs, err := fetchICal(in, u, insecure, from, to, loc)
		if err != nil {
			problems = append(problems, "Calendar: "+err.Error())
			continue
		}
		events = append(events, evs...)
	}
	for _, a := range arrs {
		u := strings.TrimRight(strings.TrimSpace(in.String(a.key)), "/")
		if u == "" {
			continue
		}
		sources++
		evs, err := a.fetch(in, u, in.String(a.key+"Key"), insecure, from, to, loc)
		if err != nil {
			problems = append(problems, a.name+": "+err.Error())
			continue
		}
		events = append(events, evs...)
	}
	if sources == 0 {
		return sdk.Output{}, errors.New("add a calendar address, or the address of Sonarr, Radarr or Lidarr, in the widget's settings")
	}
	if len(problems) == sources {
		return sdk.Output{}, errors.New(strings.Join(problems, "; "))
	}

	// leave out what is already over today
	kept := events[:0]
	for _, e := range events {
		end := e.End
		if end.IsZero() || end.Before(e.Start) {
			end = e.Start
		}
		if e.AllDay || !end.Before(now) {
			kept = append(kept, e)
		}
	}
	events = kept
	sort.SliceStable(events, func(i, j int) bool {
		a, b := events[i], events[j]
		if !a.Start.Equal(b.Start) {
			return a.Start.Before(b.Start)
		}
		if a.AllDay != b.AllDay {
			return a.AllDay
		}
		return a.Title < b.Title
	})
	h12 := in.String("clock") == "12h"
	var out sdk.Output
	for _, p := range problems { // one source failed: say so, show the rest
		in.Log("%s", p)
		out.Items = append(out.Items, sdk.Item{Title: "Couldn't read " + p})
	}
	for _, e := range events {
		if len(out.Items) >= limit {
			break
		}
		meta := when(e, now, h12)
		if e.Note != "" {
			meta += " · " + e.Note
		}
		out.Items = append(out.Items, sdk.Item{Title: e.Title, Meta: meta, Link: e.Link})
	}
	if len(events) == 0 && len(problems) == 0 {
		out.Items = []sdk.Item{{Title: fmt.Sprintf("Nothing in the next %d days", days)}}
	}
	return out, nil
}

// when: "Today 19:30", "Tomorrow, all day", "Fri 19 Dec 20:00",
// "Mon 22 Dec – Wed 24 Dec".
func when(e event, now time.Time, h12 bool) string {
	day := func(t time.Time) string {
		today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
		d := time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, now.Location())
		switch {
		case d.Equal(today):
			return "Today"
		case d.Equal(today.AddDate(0, 0, 1)):
			return "Tomorrow"
		case d.Before(today):
			return "Since " + t.Format("Mon 2 Jan")
		}
		return t.Format("Mon 2 Jan")
	}
	if e.AllDay {
		if !e.End.IsZero() && e.End.Sub(e.Start) > 24*time.Hour+time.Hour { // several days (+1h: DST)
			last := e.End.AddDate(0, 0, -1)
			if sd := day(e.Start); strings.HasPrefix(sd, "Since") { // started before today
				return "Until " + last.Format("Mon 2 Jan")
			}
			return day(e.Start) + " – " + last.Format("Mon 2 Jan")
		}
		return day(e.Start) + ", all day"
	}
	clock := e.Start.Format("15:04")
	if h12 {
		clock = e.Start.Format("3:04 PM")
	}
	return day(e.Start) + " " + clock
}

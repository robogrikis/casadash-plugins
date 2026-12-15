package main

import (
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/robogrikis/casadash-plugins/sdk"
)

// fetchICal reads one iCal (.ics) calendar and returns its events that
// touch [from, to), with repeating events expanded.
func fetchICal(in sdk.Input, u string, insecure bool, from, to time.Time, loc *time.Location) ([]event, error) {
	resp, err := in.Fetch(sdk.Request{URL: u, Headers: map[string]string{"Accept": "text/calendar"}, Insecure: insecure})
	if err != nil {
		return nil, err
	}
	if !resp.OK() {
		if resp.Status == 401 || resp.Status == 403 {
			return nil, fmt.Errorf("HTTP %d: the calendar needs a login; use its secret or public iCal address", resp.Status)
		}
		return nil, httpError(resp, "check the calendar address")
	}
	if !strings.Contains(resp.Body, "BEGIN:VCALENDAR") {
		return nil, errors.New("the address doesn't return an iCal calendar (.ics)")
	}
	return parseICal(resp.Body, from, to, loc), nil
}

// vevent: the parts of a VEVENT this plugin uses.
type vevent struct {
	uid, summary, url, status string
	start, end                time.Time
	allDay                    bool
	dur                       time.Duration
	hasDur                    bool
	rrule                     string
	exdates                   []time.Time
	recurrenceID              time.Time
}

// prop: one content line, e.g. DTSTART;TZID=Europe/Berlin:20261215T190000
type prop struct {
	name   string
	params map[string]string
	value  string
}

// unfold joins folded lines (a line starting with a space or tab
// continues the previous one) and splits them into properties.
func unfold(body string) []prop {
	body = strings.ReplaceAll(body, "\r\n", "\n")
	var lines []string
	for _, l := range strings.Split(body, "\n") {
		if (strings.HasPrefix(l, " ") || strings.HasPrefix(l, "\t")) && len(lines) > 0 {
			lines[len(lines)-1] += l[1:]
			continue
		}
		lines = append(lines, strings.TrimRight(l, "\r"))
	}
	var out []prop
	for _, l := range lines {
		// the value starts at the first colon outside a quoted parameter
		quoted, colon := false, -1
		for i, c := range l {
			if c == '"' {
				quoted = !quoted
			} else if c == ':' && !quoted {
				colon = i
				break
			}
		}
		if colon < 0 {
			continue
		}
		parts := strings.Split(l[:colon], ";")
		p := prop{name: strings.ToUpper(parts[0]), params: map[string]string{}, value: l[colon+1:]}
		for _, kv := range parts[1:] {
			if k, v, ok := strings.Cut(kv, "="); ok {
				p.params[strings.ToUpper(k)] = strings.Trim(v, `"`)
			}
		}
		out = append(out, p)
	}
	return out
}

// text unescapes a TEXT value.
func text(s string) string {
	r := strings.NewReplacer(`\n`, " ", `\N`, " ", `\,`, ",", `\;`, ";", `\\`, `\`)
	return strings.TrimSpace(r.Replace(s))
}

// parseTime reads a DATE or DATE-TIME value: UTC ("Z"), with a TZID, or
// floating (shown in loc). An unknown TZID (e.g. a Windows zone name)
// falls back to loc.
func parseTime(p prop, loc *time.Location) (t time.Time, allDay bool, err error) {
	v := strings.TrimSpace(p.value)
	if i := strings.IndexByte(v, ','); i >= 0 { // a list: the first one
		v = v[:i]
	}
	if p.params["VALUE"] == "DATE" || len(v) == 8 {
		t, err = time.ParseInLocation("20060102", v, loc)
		return t, true, err
	}
	if strings.HasSuffix(v, "Z") {
		t, err = time.Parse("20060102T150405Z", v)
		return t, false, err
	}
	zone := loc
	if tz := p.params["TZID"]; tz != "" {
		if l, lerr := time.LoadLocation(strings.TrimPrefix(tz, "/")); lerr == nil {
			zone = l
		}
	}
	t, err = time.ParseInLocation("20060102T150405", v, zone)
	return t, false, err
}

var durRe = regexp.MustCompile(`^([+-])?P(?:(\d+)W)?(?:(\d+)D)?(?:T(?:(\d+)H)?(?:(\d+)M)?(?:(\d+)S)?)?$`)

// parseDuration reads a DURATION value like PT1H30M or P2D.
func parseDuration(s string) (time.Duration, bool) {
	m := durRe.FindStringSubmatch(strings.TrimSpace(s))
	if m == nil {
		return 0, false
	}
	n := func(i int) time.Duration { v, _ := strconv.Atoi(m[i]); return time.Duration(v) }
	d := n(2)*7*24*time.Hour + n(3)*24*time.Hour + n(4)*time.Hour + n(5)*time.Minute + n(6)*time.Second
	if m[1] == "-" {
		d = -d
	}
	return d, true
}

func parseICal(body string, from, to time.Time, loc *time.Location) []event {
	var events []vevent
	var cur *vevent
	depth := 0 // inside VALARM etc. within a VEVENT
	for _, p := range unfold(body) {
		switch {
		case p.name == "BEGIN" && strings.EqualFold(p.value, "VEVENT"):
			cur, depth = &vevent{}, 0
			continue
		case p.name == "END" && strings.EqualFold(p.value, "VEVENT"):
			if cur != nil && !cur.start.IsZero() {
				events = append(events, *cur)
			}
			cur = nil
			continue
		}
		if cur == nil {
			continue
		}
		if p.name == "BEGIN" {
			depth++
		} else if p.name == "END" {
			depth--
		}
		if depth > 0 {
			continue
		}
		switch p.name {
		case "UID":
			cur.uid = p.value
		case "SUMMARY":
			cur.summary = text(p.value)
		case "URL":
			cur.url = strings.TrimSpace(p.value)
		case "STATUS":
			cur.status = strings.ToUpper(strings.TrimSpace(p.value))
		case "DTSTART":
			if t, allDay, err := parseTime(p, loc); err == nil {
				cur.start, cur.allDay = t, allDay
			}
		case "DTEND":
			if t, _, err := parseTime(p, loc); err == nil {
				cur.end = t
			}
		case "DURATION":
			cur.dur, cur.hasDur = parseDuration(p.value)
		case "RRULE":
			cur.rrule = p.value
		case "EXDATE":
			for _, v := range strings.Split(p.value, ",") {
				q := p
				q.value = v
				if t, _, err := parseTime(q, loc); err == nil {
					cur.exdates = append(cur.exdates, t)
				}
			}
		case "RECURRENCE-ID":
			if t, _, err := parseTime(p, loc); err == nil {
				cur.recurrenceID = t
			}
		}
	}

	// moved or changed occurrences replace the generated ones
	moved := map[string]map[int64]bool{}
	for _, e := range events {
		if !e.recurrenceID.IsZero() {
			if moved[e.uid] == nil {
				moved[e.uid] = map[int64]bool{}
			}
			moved[e.uid][e.recurrenceID.Unix()] = true
		}
	}

	var out []event
	for _, e := range events {
		if e.status == "CANCELLED" {
			continue
		}
		dur := e.dur
		switch {
		case e.hasDur:
		case !e.end.IsZero():
			dur = e.end.Sub(e.start)
		case e.allDay:
			dur = 24 * time.Hour
		}
		link := ""
		if strings.HasPrefix(e.url, "https://") || strings.HasPrefix(e.url, "http://") {
			link = e.url
		}
		title := e.summary
		if title == "" {
			title = "(no title)"
		}
		starts := []time.Time{e.start}
		if e.rrule != "" && e.recurrenceID.IsZero() {
			starts = expand(e.start, e.rrule, e.allDay, from.Add(-dur), to)
		}
		skip := map[int64]bool{}
		for _, x := range e.exdates {
			skip[x.Unix()] = true
		}
		for _, s := range starts {
			if skip[s.Unix()] || (e.recurrenceID.IsZero() && moved[e.uid][s.Unix()]) {
				continue
			}
			end := s.Add(dur)
			if e.allDay {
				// all-day events are calendar days in the viewer's zone
				s = time.Date(s.Year(), s.Month(), s.Day(), 0, 0, 0, 0, loc)
				days := int((dur + 12*time.Hour) / (24 * time.Hour))
				if days < 1 {
					days = 1
				}
				end = s.AddDate(0, 0, days)
			}
			if !s.Before(to) || (end.After(s) && !end.After(from)) || (!end.After(s) && s.Before(from)) {
				continue
			}
			ev := event{Title: title, Start: s.In(loc), End: end.In(loc), AllDay: e.allDay, Link: link}
			out = append(out, ev)
		}
	}
	return out
}

// rule: the RRULE parts this plugin understands.
type rule struct {
	freq       string
	interval   int
	count      int
	until      time.Time
	byDay      []weekdayN // e.g. MO, 2TU, -1FR
	byMonthDay []int
	byMonth    []int
}

type weekdayN struct {
	n   int // 0: every one; 2: the second; -1: the last
	day time.Weekday
}

var weekdays = map[string]time.Weekday{"SU": time.Sunday, "MO": time.Monday, "TU": time.Tuesday, "WE": time.Wednesday, "TH": time.Thursday, "FR": time.Friday, "SA": time.Saturday}

func parseRule(s string, loc *time.Location) (rule, error) {
	r := rule{interval: 1}
	for _, part := range strings.Split(s, ";") {
		k, v, _ := strings.Cut(part, "=")
		switch strings.ToUpper(k) {
		case "FREQ":
			r.freq = strings.ToUpper(v)
		case "INTERVAL":
			if n, err := strconv.Atoi(v); err == nil && n > 0 {
				r.interval = n
			}
		case "COUNT":
			r.count, _ = strconv.Atoi(v)
		case "UNTIL":
			t, _, err := parseTime(prop{value: v, params: map[string]string{}}, loc)
			if err != nil {
				return r, err
			}
			if len(v) == 8 { // a date: the whole day counts
				t = t.AddDate(0, 0, 1).Add(-time.Second)
			}
			r.until = t
		case "BYDAY":
			for _, d := range strings.Split(v, ",") {
				d = strings.ToUpper(strings.TrimSpace(d))
				if len(d) < 2 {
					return r, fmt.Errorf("BYDAY %q", d)
				}
				wd, ok := weekdays[d[len(d)-2:]]
				if !ok {
					return r, fmt.Errorf("BYDAY %q", d)
				}
				n := 0
				if num := d[:len(d)-2]; num != "" {
					var err error
					if n, err = strconv.Atoi(num); err != nil {
						return r, fmt.Errorf("BYDAY %q", d)
					}
				}
				r.byDay = append(r.byDay, weekdayN{n, wd})
			}
		case "BYMONTHDAY":
			for _, d := range strings.Split(v, ",") {
				n, err := strconv.Atoi(d)
				if err != nil {
					return r, fmt.Errorf("BYMONTHDAY %q", d)
				}
				r.byMonthDay = append(r.byMonthDay, n)
			}
		case "BYMONTH":
			for _, d := range strings.Split(v, ",") {
				n, err := strconv.Atoi(d)
				if err != nil || n < 1 || n > 12 {
					return r, fmt.Errorf("BYMONTH %q", d)
				}
				r.byMonth = append(r.byMonth, n)
			}
		case "WKST", "":
		default: // BYSETPOS, BYHOUR, BYWEEKNO, ...: not understood
			return r, fmt.Errorf("%s is not supported", k)
		}
	}
	switch r.freq {
	case "DAILY", "WEEKLY", "MONTHLY", "YEARLY":
	default:
		return r, fmt.Errorf("FREQ=%s is not supported", r.freq)
	}
	return r, nil
}

// maxSteps bounds the work for one repeating event (e.g. a daily event
// since 1990 is about 13,000 steps).
const maxSteps = 40000

// expand returns the starts of a repeating event that fall in
// [from, to), counting from start for COUNT. A rule this plugin doesn't
// understand gives only the first date.
func expand(start time.Time, rr string, allDay bool, from, to time.Time) []time.Time {
	r, err := parseRule(rr, start.Location())
	if err != nil {
		return []time.Time{start}
	}
	var out []time.Time
	n := 0 // occurrences so far, for COUNT
	emit := func(t time.Time) bool {
		if t.Before(start) {
			return true
		}
		if !r.until.IsZero() && t.After(r.until) || !t.Before(to) {
			return false
		}
		n++
		if r.count > 0 && n > r.count {
			return false
		}
		if !t.Before(from) {
			out = append(out, t)
		}
		return true
	}
	at := func(y int, m time.Month, d int) time.Time { // the start's time of day on a date
		return time.Date(y, m, d, start.Hour(), start.Minute(), start.Second(), 0, start.Location())
	}
	inMonths := func(m time.Month) bool {
		if len(r.byMonth) == 0 {
			return true
		}
		for _, x := range r.byMonth {
			if time.Month(x) == m {
				return true
			}
		}
		return false
	}
	for step := 0; step < maxSteps; step++ {
		var cands []time.Time
		switch r.freq {
		case "DAILY":
			t := start.AddDate(0, 0, step*r.interval)
			if inMonths(t.Month()) && dayMatches(r.byDay, t.Weekday()) {
				cands = append(cands, t)
			}
		case "WEEKLY":
			week := start.AddDate(0, 0, step*7*r.interval)
			if len(r.byDay) == 0 {
				cands = append(cands, week)
				break
			}
			monday := week.AddDate(0, 0, -((int(week.Weekday()) + 6) % 7))
			for i := 0; i < 7; i++ {
				t := monday.AddDate(0, 0, i)
				if dayMatches(r.byDay, t.Weekday()) && inMonths(t.Month()) {
					cands = append(cands, t)
				}
			}
		case "MONTHLY":
			first := time.Date(start.Year(), start.Month()+time.Month(step*r.interval), 1, 0, 0, 0, 0, start.Location())
			if !inMonths(first.Month()) {
				break
			}
			cands = monthDays(r, first, start, at)
		case "YEARLY":
			y := start.Year() + step*r.interval
			if len(r.byMonth) == 0 && len(r.byDay) == 0 && len(r.byMonthDay) == 0 {
				if t := at(y, start.Month(), start.Day()); t.Day() == start.Day() { // 29 Feb only in leap years
					cands = append(cands, t)
				}
				break
			}
			months := r.byMonth
			if len(months) == 0 {
				months = []int{int(start.Month())}
			}
			for _, m := range months {
				cands = append(cands, monthDays(r, time.Date(y, time.Month(m), 1, 0, 0, 0, 0, start.Location()), start, at)...)
			}
		}
		for _, t := range cands {
			if !emit(t) {
				return out
			}
		}
		// stop once a whole period lies past the window
		if probe := periodStart(r, start, step); !probe.Before(to) {
			return out
		}
	}
	return out
}

// periodStart: the first day of the period after step.
func periodStart(r rule, start time.Time, step int) time.Time {
	switch r.freq {
	case "DAILY":
		return start.AddDate(0, 0, (step+1)*r.interval)
	case "WEEKLY":
		w := start.AddDate(0, 0, (step+1)*7*r.interval)
		return w.AddDate(0, 0, -((int(w.Weekday())+6)%7)-1)
	case "MONTHLY":
		return time.Date(start.Year(), start.Month()+time.Month((step+1)*r.interval), 1, 0, 0, 0, 0, start.Location())
	}
	return time.Date(start.Year()+(step+1)*r.interval, 1, 1, 0, 0, 0, 0, start.Location())
}

func dayMatches(days []weekdayN, wd time.Weekday) bool {
	if len(days) == 0 {
		return true
	}
	for _, d := range days {
		if d.day == wd {
			return true
		}
	}
	return false
}

// monthDays: the dates in the month starting at first that the rule picks
// (BYMONTHDAY, BYDAY with or without a number, else the start's day).
func monthDays(r rule, first, start time.Time, at func(int, time.Month, int) time.Time) []time.Time {
	y, m := first.Year(), first.Month()
	last := first.AddDate(0, 1, -1).Day()
	var days []int
	for _, d := range r.byMonthDay {
		if d < 0 {
			d = last + 1 + d
		}
		if d >= 1 && d <= last {
			days = append(days, d)
		}
	}
	for _, bd := range r.byDay {
		var hits []int
		for d := 1; d <= last; d++ {
			if time.Date(y, m, d, 0, 0, 0, 0, first.Location()).Weekday() == bd.day {
				hits = append(hits, d)
			}
		}
		switch {
		case bd.n == 0:
			days = append(days, hits...)
		case bd.n > 0 && bd.n <= len(hits):
			days = append(days, hits[bd.n-1])
		case bd.n < 0 && -bd.n <= len(hits):
			days = append(days, hits[len(hits)+bd.n])
		}
	}
	if len(r.byMonthDay) == 0 && len(r.byDay) == 0 && start.Day() <= last {
		days = append(days, start.Day())
	}
	// in date order, without repeats
	seen := map[int]bool{}
	var out []time.Time
	for d := 1; d <= last; d++ {
		for _, x := range days {
			if x == d && !seen[d] {
				seen[d] = true
				out = append(out, at(y, m, d))
			}
		}
	}
	return out
}

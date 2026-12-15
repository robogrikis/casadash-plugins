package main

import (
	"errors"
	"fmt"
	"net/url"
	"strings"
	"time"

	"github.com/robogrikis/casadash-plugins/sdk"
)

// arr: one of Sonarr, Radarr, Lidarr. Each is one request a run.
type arr struct {
	key, name string
	fetch     func(in sdk.Input, base, apiKey string, insecure bool, from, to time.Time, loc *time.Location) ([]event, error)
}

var arrs = []arr{
	{"sonarr", "Sonarr", sonarr},
	{"radarr", "Radarr", radarr},
	{"lidarr", "Lidarr", lidarr},
}

// arrGet asks an *arr's calendar API; the key goes only in the header.
func arrGet(in sdk.Input, base, path, apiKey string, insecure bool, from, to time.Time, extra string, v any) error {
	if strings.TrimSpace(apiKey) == "" {
		return errors.New("the API key is missing")
	}
	u := fmt.Sprintf("%s%s?start=%s&end=%s%s", base, path,
		url.QueryEscape(from.UTC().Format(time.RFC3339)), url.QueryEscape(to.UTC().Format(time.RFC3339)), extra)
	resp, err := in.Fetch(sdk.Request{URL: u, Headers: map[string]string{"X-Api-Key": apiKey, "Accept": "application/json"}, Insecure: insecure})
	if err != nil {
		return err
	}
	if !resp.OK() {
		return httpError(resp, "check the address (add the URL base if you set one)")
	}
	if err := resp.JSON(v); err != nil {
		return errors.New("the answer isn't from its API: check the address")
	}
	return nil
}

// httpError: a short error for a failed request, without the page it
// returned (often a whole HTML page).
func httpError(resp sdk.Response, notFound string) error {
	switch resp.Status {
	case 401, 403:
		return sdk.HTTPError(resp) // "check the API key or password"
	case 404:
		return fmt.Errorf("HTTP 404: %s", notFound)
	}
	return fmt.Errorf("HTTP %d", resp.Status)
}

func sonarr(in sdk.Input, base, apiKey string, insecure bool, from, to time.Time, loc *time.Location) ([]event, error) {
	var eps []struct {
		Title         string `json:"title"`
		SeasonNumber  int    `json:"seasonNumber"`
		EpisodeNumber int    `json:"episodeNumber"`
		AirDateUtc    string `json:"airDateUtc"`
		Runtime       int    `json:"runtime"`
		HasFile       bool   `json:"hasFile"`
		Series        struct {
			Title     string `json:"title"`
			TitleSlug string `json:"titleSlug"`
			Runtime   int    `json:"runtime"`
		} `json:"series"`
	}
	if err := arrGet(in, base, "/api/v3/calendar", apiKey, insecure, from, to, "&includeSeries=true&unmonitored=false", &eps); err != nil {
		return nil, err
	}
	var out []event
	for _, e := range eps {
		t, err := time.Parse(time.RFC3339, e.AirDateUtc)
		if err != nil {
			continue
		}
		title := fmt.Sprintf("%s S%02dE%02d", e.Series.Title, e.SeasonNumber, e.EpisodeNumber)
		if e.Title != "" && e.Title != "TBA" {
			title += " · " + e.Title
		}
		ev := event{Title: title, Start: t.In(loc)}
		if rt := max(e.Runtime, e.Series.Runtime); rt > 0 {
			ev.End = ev.Start.Add(time.Duration(rt) * time.Minute)
		}
		if e.HasFile {
			ev.Note = "downloaded"
		}
		if e.Series.TitleSlug != "" {
			ev.Link = base + "/series/" + url.PathEscape(e.Series.TitleSlug)
		}
		out = append(out, ev)
	}
	return out, nil
}

func radarr(in sdk.Input, base, apiKey string, insecure bool, from, to time.Time, loc *time.Location) ([]event, error) {
	var movies []struct {
		Title           string `json:"title"`
		Year            int    `json:"year"`
		InCinemas       string `json:"inCinemas"`
		DigitalRelease  string `json:"digitalRelease"`
		PhysicalRelease string `json:"physicalRelease"`
		HasFile         bool   `json:"hasFile"`
		TitleSlug       string `json:"titleSlug"`
	}
	if err := arrGet(in, base, "/api/v3/calendar", apiKey, insecure, from, to, "&unmonitored=false", &movies); err != nil {
		return nil, err
	}
	var out []event
	for _, m := range movies {
		for _, r := range []struct{ date, what string }{{m.InCinemas, "in cinemas"}, {m.DigitalRelease, "digital release"}, {m.PhysicalRelease, "on disc"}} {
			d, ok := releaseDay(r.date, loc)
			if !ok || d.Before(from) || !d.Before(to) {
				continue
			}
			ev := event{Title: m.Title, Start: d, End: d.AddDate(0, 0, 1), AllDay: true, Note: r.what}
			if m.HasFile {
				ev.Note += ", downloaded"
			}
			if m.TitleSlug != "" {
				ev.Link = base + "/movie/" + url.PathEscape(m.TitleSlug)
			}
			out = append(out, ev)
		}
	}
	return out, nil
}

func lidarr(in sdk.Input, base, apiKey string, insecure bool, from, to time.Time, loc *time.Location) ([]event, error) {
	var albums []struct {
		Title          string `json:"title"`
		ReleaseDate    string `json:"releaseDate"`
		ForeignAlbumID string `json:"foreignAlbumId"`
		Artist         struct {
			ArtistName string `json:"artistName"`
		} `json:"artist"`
	}
	if err := arrGet(in, base, "/api/v1/calendar", apiKey, insecure, from, to, "&includeArtist=true&unmonitored=false", &albums); err != nil {
		return nil, err
	}
	var out []event
	for _, a := range albums {
		d, ok := releaseDay(a.ReleaseDate, loc)
		if !ok || d.Before(from) || !d.Before(to) {
			continue
		}
		title := a.Title
		if a.Artist.ArtistName != "" {
			title = a.Artist.ArtistName + " – " + a.Title
		}
		ev := event{Title: title, Start: d, End: d.AddDate(0, 0, 1), AllDay: true, Note: "album"}
		if a.ForeignAlbumID != "" {
			ev.Link = base + "/album/" + url.PathEscape(a.ForeignAlbumID)
		}
		out = append(out, ev)
	}
	return out, nil
}

// releaseDay: a release date ("2026-12-19T00:00:00Z" or "2026-12-19") as
// that calendar day at midnight in loc. Release dates are days, not times.
func releaseDay(s string, loc *time.Location) (time.Time, bool) {
	if len(s) < 10 {
		return time.Time{}, false
	}
	d, err := time.ParseInLocation("2006-01-02", s[:10], loc)
	return d, err == nil
}

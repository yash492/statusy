package httphandler

import (
	"context"
	"fmt"
	"html"
	"regexp"
	"strings"
	"time"

	"github.com/gorilla/feeds"
	"github.com/yash492/statusy/internal/command"
	"github.com/yash492/statusy/internal/common/statusnormalizer"
	"github.com/yash492/statusy/internal/port/httphandler/generated/api"
)

// markdownEscape is a Markdown backslash escape, which some providers leave in their text.
var markdownEscape = regexp.MustCompile("\\\\([!-/:-@\\[-`{-~])")

// (GET /statuspages/{statuspageSlug}/feed.atom)
func (h Handler) GetAtomFeed(ctx context.Context, request api.GetAtomFeedRequestObject) (api.GetAtomFeedResponseObject, error) {
	result, err := h.GetFeedCmd.Execute(ctx, request.StatuspageSlug)
	if err != nil {
		return nil, err
	}

	feed := newFeed(result)
	atom := (&feeds.Atom{Feed: feed}).AtomFeed()
	// Atom needs an author, and an ID that is not shared with the status page.
	atom.Author = &feeds.AtomAuthor{AtomPerson: feeds.AtomPerson{Name: result.Service.Name}}
	atom.Id = "tag:statusy,2026:feed/" + result.Service.Slug

	body, err := feeds.ToXML(atom)
	if err != nil {
		return nil, err
	}
	return api.GetAtomFeed200ApplicationatomXmlCharsetUtf8Response{
		Body:          strings.NewReader(body),
		ContentLength: int64(len(body)),
	}, nil
}

// (GET /statuspages/{statuspageSlug}/feed.rss)
func (h Handler) GetRssFeed(ctx context.Context, request api.GetRssFeedRequestObject) (api.GetRssFeedResponseObject, error) {
	result, err := h.GetFeedCmd.Execute(ctx, request.StatuspageSlug)
	if err != nil {
		return nil, err
	}

	body, err := newFeed(result).ToRss()
	if err != nil {
		return nil, err
	}
	return api.GetRssFeed200ApplicationrssXmlCharsetUtf8Response{
		Body:          strings.NewReader(body),
		ContentLength: int64(len(body)),
	}, nil
}

func newFeed(result command.GetFeedResult) *feeds.Feed {
	// An empty feed still needs a date.
	updated := time.Now()
	if len(result.Entries) > 0 {
		updated = result.Entries[0].UpdatedAt
	}

	feed := &feeds.Feed{
		Title:       result.Service.Name + " status",
		Link:        &feeds.Link{Href: result.Service.URL},
		Description: "Incidents and scheduled maintenance for " + result.Service.Name,
		Updated:     updated.UTC(),
	}
	for _, e := range result.Entries {
		kind, prefix := "incident", "Incident: "
		if e.Maintenance != nil {
			kind, prefix = "maintenance", "Maintenance: "
		}
		feed.Add(&feeds.Item{
			Id:          fmt.Sprintf("tag:statusy,2026:%s/%d", kind, e.ID),
			IsPermaLink: "false",
			Title:       prefix + e.Title,
			Link:        &feeds.Link{Href: e.Link},
			Description: describe(e),
			Created:     e.CreatedAt.UTC(),
			Updated:     e.UpdatedAt.UTC(),
		})
	}
	return feed
}

// describe writes an entry as HTML. Providers' text is escaped: it is not trusted.
func describe(e command.FeedEntry) string {
	const layout = "2 Jan 2006 15:04 UTC"
	var b strings.Builder
	if m := e.Maintenance; m != nil {
		fmt.Fprintf(&b, "<p>Window: %s to %s</p>", m.StartsAt.UTC().Format(layout), m.EndsAt.UTC().Format(layout))
	}
	if len(e.Components) > 0 {
		b.WriteString("<p><strong>Affected components</strong></p><ul>")
		for _, name := range e.Components {
			fmt.Fprintf(&b, "<li>%s</li>", html.EscapeString(name))
		}
		b.WriteString("</ul>")
	}
	for _, u := range e.Updates {
		status := statusnormalizer.ParseIncidentStatus(u.Status).ForDisplay()
		if e.Maintenance != nil {
			status = statusnormalizer.ParseMaintenanceStatus(u.Status).ForDisplay()
		}
		text := html.EscapeString(markdownEscape.ReplaceAllString(u.Description, "$1"))
		fmt.Fprintf(&b, "<p><strong>%s</strong> (%s)<br>%s</p>",
			html.EscapeString(status), u.StatusTime.UTC().Format(layout), strings.ReplaceAll(text, "\n", "<br>"))
	}
	return b.String()
}

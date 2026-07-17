package google

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/ratelimit"
	"google.golang.org/api/calendar/v3"
	"google.golang.org/api/option"
)

// newTestGCalClient builds a GCalClient whose calendar.Service is aimed at a
// local test server, so ListEvents can be exercised with canned responses.
func newTestGCalClient(t *testing.T, serverURL string) *GCalClient {
	t.Helper()
	svc, err := calendar.NewService(context.Background(),
		option.WithoutAuthentication(),
		option.WithHTTPClient(http.DefaultClient),
		option.WithEndpoint(serverURL),
	)
	require.NoError(t, err)
	return &GCalClient{
		Client:      svc,
		RateLimiter: ratelimit.NewUnlimited(),
		CalendarId:  "test-calendar",
	}
}

// eventItem renders one events-list item with a non-nil reminders field
// (a nil reminders would trip the separate cs-6df panic and mask this test).
func eventItem(id string) string {
	return fmt.Sprintf(`{"id":%q,"iCalUID":%q,"summary":"e-%s",`+
		`"start":{"dateTime":"2026-07-16T10:00:00Z"},`+
		`"end":{"dateTime":"2026-07-16T11:00:00Z"},`+
		`"reminders":{"useDefault":false}}`, id, id, id)
}

// cs-v7u validation: when the result is paginated, ListEvents appends page 1
// twice. loadPages accumulates later pages INTO eventList.Items (which still
// holds page 1), then the caller re-maps that whole slice - so page-1 events
// are counted a second time.
//
// EXPECTED TO FAIL on unmodified fork main: three distinct events across two
// pages come back as five, with page 1 duplicated.
func TestListEvents_Paginated_NoDuplicates(t *testing.T) {
	// page 1: two events + a nextPageToken; page 2: one event, no token.
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Query().Get("pageToken") == "" {
			fmt.Fprintf(w, `{"items":[%s,%s],"nextPageToken":"PAGE2"}`, eventItem("a"), eventItem("b"))
			return
		}
		fmt.Fprintf(w, `{"items":[%s]}`, eventItem("c"))
	}))
	defer server.Close()

	client := newTestGCalClient(t, server.URL)
	events, err := client.ListEvents(context.Background(), time.Now(), time.Now().Add(24*time.Hour))
	require.NoError(t, err)

	ids := map[string]int{}
	for _, e := range events {
		ids[e.ID]++
	}
	assert.Len(t, events, 3, "3 distinct events across 2 pages must return 3, not %d", len(events))
	for id, n := range ids {
		assert.Equalf(t, 1, n, "event %s appears %d times - page 1 is double-appended", id, n)
	}
}

// Boundary: a single-page result (no nextPageToken) must NOT trip the bug -
// this passes on current code and guards against a fix that over-corrects.
func TestListEvents_SinglePage_NoDuplicates(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprintf(w, `{"items":[%s,%s]}`, eventItem("a"), eventItem("b"))
	}))
	defer server.Close()

	client := newTestGCalClient(t, server.URL)
	events, err := client.ListEvents(context.Background(), time.Now(), time.Now().Add(24*time.Hour))
	require.NoError(t, err)
	assert.Len(t, events, 2)
}

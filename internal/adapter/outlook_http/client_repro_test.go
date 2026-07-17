package outlook_http

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// stubTransport returns a fixed status code and body for every request,
// letting us drive OutlookClient without a live Graph endpoint.
type stubTransport struct {
	status int
	body   string
}

func (s stubTransport) RoundTrip(_ *http.Request) (*http.Response, error) {
	return &http.Response{
		StatusCode: s.status,
		Body:       io.NopCloser(strings.NewReader(s.body)),
		Header:     make(http.Header),
	}, nil
}

// cs-51r validation: ListEvents returns (nil, nil) - an empty list with no
// error - when Graph responds with a non-200. A caller cannot distinguish
// "calendar is empty" from "Graph returned 429", so the controller treats
// every previously-synced copy as deleted-at-source.
//
// EXPECTED TO FAIL on unmodified fork main: the assertion that a non-200
// surfaces as an error does not hold today (client.go:52-54 returns nil, nil).
func TestListEvents_NonOK_ReturnsError(t *testing.T) {
	for _, status := range []int{http.StatusTooManyRequests, http.StatusInternalServerError} {
		client := &OutlookClient{
			Client:     &http.Client{Transport: stubTransport{status: status, body: `{"error":"transient"}`}},
			CalendarID: "test-calendar",
		}

		events, err := client.ListEvents(context.Background(), time.Now(), time.Now().Add(time.Hour))

		require.Error(t, err, "status %d must surface as an error, not (nil, nil)", status)
		assert.Nil(t, events, "no events should be returned on a non-200")
	}
}

// sequenceTransport returns a scripted response per call, in order, so a test
// can drive the @odata.nextLink pagination loop across multiple pages.
type sequenceTransport struct {
	responses []struct {
		status int
		body   string
	}
	call int
}

func (s *sequenceTransport) RoundTrip(_ *http.Request) (*http.Response, error) {
	r := s.responses[s.call]
	if s.call < len(s.responses)-1 {
		s.call++
	}
	return &http.Response{
		StatusCode: r.status,
		Body:       io.NopCloser(strings.NewReader(r.body)),
		Header:     make(http.Header),
	}, nil
}

// cs-386 validation: the @odata.nextLink pagination loop (client.go:69-88)
// never checks resp.StatusCode. When page 1 succeeds with a nextLink but page
// 2 returns a 429, the error body unmarshals into an empty page with no
// nextLink, the loop terminates, and ListEvents returns the events gathered so
// far with a nil error - a silently truncated list. The controller then
// deletes the missing tail from the sink.
//
// EXPECTED TO FAIL on unmodified fork main: page 2's 429 is swallowed and
// ListEvents returns (partial, nil) instead of surfacing the error.
func TestListEvents_PaginationNonOK_ReturnsError(t *testing.T) {
	// Page 1 succeeds with a nextLink (empty value array keeps the event-decode
	// path out of it, so the only thing that can error is the page-2 status).
	// Page 2 throttles with a 429.
	tr := &sequenceTransport{responses: []struct {
		status int
		body   string
	}{
		{http.StatusOK, `{"value":[],"@odata.nextLink":"https://graph/next"}`},
		{http.StatusTooManyRequests, `{"error":"throttled"}`},
	}}
	client := &OutlookClient{Client: &http.Client{Transport: tr}, CalendarID: "test-calendar"}

	events, err := client.ListEvents(context.Background(), time.Now(), time.Now().Add(time.Hour))

	require.Error(t, err, "a 429 mid-pagination must surface as an error, not a silently truncated list")
	assert.Nil(t, events, "no partial list should be returned when pagination fails")
}

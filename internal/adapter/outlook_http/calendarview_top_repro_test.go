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

// capturingTransport records the last request URL and returns a canned status.
type capturingTransport struct {
	lastURL string
	status  int
	body    string
}

func (c *capturingTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	c.lastURL = r.URL.String()
	return &http.Response{
		StatusCode: c.status,
		Body:       io.NopCloser(strings.NewReader(c.body)),
		Header:     make(http.Header),
	}, nil
}

// The CalendarView query set no $top, so Graph paged at its small default and
// a large window needed many round-trips. $top=250 caps that; it must appear
// in the request URL.
func TestListEvents_RequestsLargePageSize(t *testing.T) {
	tr := &capturingTransport{status: http.StatusOK, body: `{"value":[]}`}
	client := &OutlookClient{Client: &http.Client{Transport: tr}, CalendarID: "test-calendar"}

	_, err := client.ListEvents(context.Background(), time.Now(), time.Now().Add(time.Hour))
	require.NoError(t, err)

	assert.Contains(t, tr.lastURL, "$top=250",
		"ListEvents must set $top=250 to avoid many GETs per large calendar; request was %s", tr.lastURL)
}

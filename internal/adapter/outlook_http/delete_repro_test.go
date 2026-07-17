package outlook_http

import (
	"context"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/inovex/CalendarSync/internal/models"
)

// DeleteEvent discarded the response and never checked resp.StatusCode, so a
// 403/429/5xx delete was reported as success and the sink copy survived as an
// orphan. A real failure must error, but an already-gone delete (Graph returns
// 204 on success, 404 when the event is already deleted) must be a no-op.
//
// stubTransport is defined alongside the ListEvents tests in this package.
func TestDeleteEvent_NonOK_ReturnsError(t *testing.T) {
	mustError := []int{http.StatusForbidden, http.StatusInternalServerError, http.StatusTooManyRequests}
	for _, status := range mustError {
		client := &OutlookClient{
			Client:     &http.Client{Transport: stubTransport{status: status, body: `{"error":"nope"}`}},
			CalendarID: "test-calendar",
		}
		err := client.DeleteEvent(context.Background(), models.Event{ID: "evt-1"})
		assert.Errorf(t, err, "a %d on delete must surface as an error, not silent success", status)
	}

	mustSucceed := []int{http.StatusNoContent, http.StatusNotFound}
	for _, status := range mustSucceed {
		client := &OutlookClient{
			Client:     &http.Client{Transport: stubTransport{status: status, body: ``}},
			CalendarID: "test-calendar",
		}
		err := client.DeleteEvent(context.Background(), models.Event{ID: "evt-1"})
		assert.NoErrorf(t, err, "a %d on delete is already-gone/success, must not error", status)
	}
}

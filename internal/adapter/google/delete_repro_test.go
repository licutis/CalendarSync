package google

import (
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"google.golang.org/api/googleapi"
)

// cs-su3 validation (upstream #299): isNotFound (client.go:139-142) treats only
// HTTP 404 as "already gone". Google returns 410 Gone for an event that has
// already been deleted, so DeleteEvent (client.go:196) routes a 410 to the
// fatal `return err` path instead of the "already deleted -> nil" no-op. That
// breaks delete IDEMPOTENCY - re-deleting an already-gone event errors.
//
// isNotFound is the producer; test it directly.
// EXPECTED TO FAIL on unmodified fork main (returns false for 410).
func TestIsNotFound_TreatsGoneAsNotFound(t *testing.T) {
	gone := &googleapi.Error{Code: http.StatusGone} // 410
	assert.True(t, isNotFound(gone),
		"410 Gone must be treated as already-deleted, not a fatal error (breaks delete idempotency)")

	// Guard the existing behavior stays intact.
	notFound := &googleapi.Error{Code: http.StatusNotFound} // 404
	assert.True(t, isNotFound(notFound), "404 must still count as not-found")

	other := &googleapi.Error{Code: http.StatusInternalServerError} // 500
	assert.False(t, isNotFound(other), "500 must NOT be treated as not-found")
}

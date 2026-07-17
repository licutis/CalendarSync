package google

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"google.golang.org/api/calendar/v3"
)

// cs-6df validation: calendarEventToEvent dereferences e.Reminders.Overrides
// (event.go:30) with no nil check. Google omits the reminders field entirely
// on events read through a reader/freeBusyReader share (masked private
// events) - verified live against cap.gov 2026-07-16 - so e.Reminders is nil
// and the mapper panics on the first such event.
//
// EXPECTED TO PANIC on unmodified fork main. The event carries a valid
// Start/End (masked events do) so the test isolates the Reminders deref and
// nothing else.
func TestCalendarEventToEvent_NilReminders_NoPanic(t *testing.T) {
	masked := &calendar.Event{
		Id:      "masked-1",
		ICalUID: "masked-1",
		Start:   &calendar.EventDateTime{DateTime: "2026-07-16T10:00:00Z"},
		End:     &calendar.EventDateTime{DateTime: "2026-07-16T11:00:00Z"},
		// Reminders left nil - exactly what a masked share read returns.
	}

	assert.NotPanics(t, func() {
		_ = calendarEventToEvent(masked, "sourceID")
	}, "mapping a masked event (nil Reminders) must not panic")
}

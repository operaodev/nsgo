package windows

import (
	"testing"

	"github.com/nsgo-dev/nsgo/internal/driver"
)

func TestUIAAriaProperties(t *testing.T) {
	for _, tc := range []struct {
		current driver.AccessibilityCurrent
		invalid bool
		want    string
	}{
		{driver.AccessibilityCurrentNone, false, ""},
		{driver.AccessibilityCurrentNone, true, "invalid=true"},
		{driver.AccessibilityCurrentTrue, false, "current=true"},
		{driver.AccessibilityCurrentPage, false, "current=page"},
		{driver.AccessibilityCurrentStep, false, "current=step"},
		{driver.AccessibilityCurrentLocation, false, "current=location"},
		{driver.AccessibilityCurrentDate, false, "current=date"},
		{driver.AccessibilityCurrentTime, false, "current=time"},
		{driver.AccessibilityCurrentPage, true, "current=page;invalid=true"},
		{driver.AccessibilityCurrentStep, true, "current=step;invalid=true"},
		{driver.AccessibilityCurrent(99), false, ""},
		{driver.AccessibilityCurrent(99), true, "invalid=true"},
	} {
		if got := uiaAriaProperties(tc.current, tc.invalid); got != tc.want {
			t.Errorf("uiaAriaProperties(%v, %v) = %q, want %q", tc.current, tc.invalid, got, tc.want)
		}
	}
}

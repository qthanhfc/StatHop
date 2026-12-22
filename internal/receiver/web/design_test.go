package uiassets

import "testing"

func TestReleasedDropsOnlyPlannedMarkup(t *testing.T) {
	page := "a<!-- planned --><b>\n1</b><!-- /planned -->c<!-- note -->d<!-- planned -->2<!-- /planned -->e"
	if got := Released(page); got != "ac<!-- note -->de" {
		t.Fatal(got)
	}
}

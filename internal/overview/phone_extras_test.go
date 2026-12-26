package overview

import "testing"

func TestLayoutCanHideExtraCards(t *testing.T) {
	layout := DefaultDashboardLayout()
	layout.HideExtra = []string{"calendar", "ai"}
	if err := layout.Validate(); err != nil {
		t.Fatal(err)
	}
	for _, invalid := range [][]string{{"calendar", "calendar"}, {"music"}} {
		layout.HideExtra = invalid
		if layout.Validate() == nil {
			t.Errorf("accepted %v", invalid)
		}
	}
}

func TestLayoutSlotShowsTheVPSOrTheMarket(t *testing.T) {
	layout := DefaultDashboardLayout()
	for slot, valid := range map[string]bool{"": true, "vps": true, "market": true, "news": false} {
		layout.Slot = slot
		if got := layout.Validate() == nil; got != valid {
			t.Errorf("%q: %v", slot, got)
		}
	}
}

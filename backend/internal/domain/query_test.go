package domain

import "testing"

func TestRequestFilterValidation(t *testing.T) {
	base := RequestFilter{Scope: "nearby", Campus: CampusDongHoa, LocationID: 10, Page: Page{Limit: 20}}
	if err := base.Validate(); err != nil {
		t.Fatal(err)
	}
	for _, modify := range []func(*RequestFilter){
		func(f *RequestFilter) { f.Scope = "other" }, func(f *RequestFilter) { f.Campus = "di_an" }, func(f *RequestFilter) { f.Campus = "" },
		func(f *RequestFilter) { f.LocationID = 0 }, func(f *RequestFilter) { f.Status = "expired" }, func(f *RequestFilter) { f.Category = "all" },
		func(f *RequestFilter) { f.Page.Limit = 101 }, func(f *RequestFilter) { f.Page.Offset = -1 }, func(f *RequestFilter) { f.Scope = "requested" },
	} {
		f := base
		modify(&f)
		if err := f.Validate(); err == nil {
			t.Fatalf("invalid filter accepted: %+v", f)
		}
	}
	for _, scope := range []string{"requested", "helped"} {
		for _, status := range []string{"", "open", "in_progress", "awaiting_confirmation", "completed", "cancelled", "expired", "disputed"} {
			f := RequestFilter{Scope: scope, Status: status, Page: Page{Limit: 100}}
			if err := f.Validate(); err != nil {
				t.Fatal(err)
			}
		}
	}
}

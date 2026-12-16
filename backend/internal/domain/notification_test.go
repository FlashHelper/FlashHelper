package domain

import "testing"

func TestValidateNotificationIDs(t *testing.T) {
	for _, ids := range [][]int64{nil, {}, {1, MaxID, 1}} {
		if err := ValidateNotificationIDs(ids); err != nil {
			t.Fatalf("valid IDs %v: %v", ids, err)
		}
	}
	for _, ids := range [][]int64{{0}, {-1}, {1, MaxID + 1}} {
		if err := ValidateNotificationIDs(ids); err == nil {
			t.Fatalf("invalid IDs accepted: %v", ids)
		}
	}
}

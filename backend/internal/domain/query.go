package domain

import (
	"fmt"
	"time"
)

type Page struct{ Limit, Offset int }

func (p Page) Validate() error {
	if p.Limit < 1 || p.Limit > 100 || p.Offset < 0 {
		return InvalidProfile("limit must be 1..100 and offset must be nonnegative.")
	}
	return nil
}

type RequestFilter struct {
	Scope, Campus, Category, Status string
	LocationID                      int64
	Page                            Page
}

func (f RequestFilter) Validate() error {
	if err := f.Page.Validate(); err != nil {
		return err
	}
	if f.Scope != "nearby" && f.Scope != "requested" && f.Scope != "helped" {
		return InvalidProfile("scope must be nearby, requested or helped.")
	}
	if f.Campus != "" && f.Campus != CampusDongHoa {
		return InvalidProfile("campus must be donghoa.")
	}
	if f.Category != "" && f.Category != "borrow_item" && f.Category != "directions" && f.Category != "small_task" {
		return InvalidProfile("Invalid request category.")
	}
	switch f.Status {
	case "", "open", "in_progress", "awaiting_confirmation", "completed", "cancelled", "expired", "disputed":
	default:
		return InvalidProfile("Invalid request status.")
	}
	if f.Scope == "nearby" {
		if f.Campus == "" || f.LocationID < 1 || f.LocationID > MaxID {
			return InvalidProfile("nearby requires campus and a positive safe location_id.")
		}
		if f.Status != "" && f.Status != "open" {
			return InvalidProfile("nearby only supports status open.")
		}
	} else if f.LocationID != 0 {
		return InvalidProfile("location_id is only used with nearby.")
	}
	return nil
}

type RequestList struct {
	Items []HelpRequest
	Total int
}
type ContactList struct {
	Items []PublicUser
	Total int
}

type PointTransaction struct {
	ID                int64
	RequestID         *int64
	Description, Type string
	Amount            int
	CreatedAt         time.Time
}

func (p PointTransaction) Describe() (string, error) {
	switch p.Type {
	case "welcome_bonus":
		return "Welcome bonus", nil
	case "request_created":
		return "Request created", nil
	case "request_refunded":
		return "Request refunded", nil
	case "help_completed":
		return "Help completed", nil
	default:
		return "", fmt.Errorf("unknown point transaction type")
	}
}

type PointsWallet struct {
	Balance, HelpedCount, RequestedCount, TotalTransactions int
	Transactions                                            []PointTransaction
}

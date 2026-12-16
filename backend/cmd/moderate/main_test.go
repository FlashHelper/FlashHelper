package main

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"testing"

	"FlashHelper/internal/domain"
)

type moderatorStub struct {
	calls  int
	action string
	err    error
}

func (s *moderatorStub) Pending(context.Context, domain.Session, int) ([]domain.PendingReport, error) {
	s.calls++
	return []domain.PendingReport{}, s.err
}

func (s *moderatorStub) Act(_ context.Context, _ domain.Session, _ int64, c domain.ModerationCommand) error {
	s.calls++
	s.action = c.Action
	return s.err
}
func (s *moderatorStub) Evidence(context.Context, domain.Session, int64, int64, string) ([]domain.EvidenceMessage, error) {
	s.calls++
	return []domain.EvidenceMessage{{ID: 1, Text: "Authorized evidence"}}, s.err
}
func (s *moderatorStub) Suspend(_ context.Context, _ domain.Session, _ int64, suspended bool, _ string) error {
	s.calls++
	s.action = "unsuspend"
	if suspended {
		s.action = "suspend"
	}
	return s.err
}

func TestModerationCLIValidationAndTokenPrivacy(t *testing.T) {
	if _, err := parseOptions([]string{"queue", "--limit", "0"}); err == nil {
		t.Fatal("unbounded queue")
	}
	queue, err := parseOptions([]string{"queue", "--limit", "1"})
	if err != nil {
		t.Fatal(err)
	}
	var queueOut bytes.Buffer
	if err := dispatch(context.Background(), &moderatorStub{}, domain.Session{UserID: 4}, queue, &queueOut); err != nil || queueOut.String() != "[]\n" {
		t.Fatal("queue metadata output", queueOut.String(), err)
	}
	for _, args := range [][]string{nil, {"hold", "--request-id", "1"}, {"release-hold", "--request-id", "1", "--reason", " "}, {"complete", "--request-id", "1"},
		{"hold", "--request-id", "1", "--report-id", "2", "--reason", "why"}, {"evidence", "--request-id", "1", "--report-id", "2"},
		{"suspend", "--user-id", "1"}, {"unsuspend", "--user-id", "0", "--reason", "why"}, {"hold", "--request-id", "1", "--reason", "why", "--token", "secret"}} {
		if _, err := parseOptions(args); err == nil {
			t.Fatal("invalid args accepted", args)
		}
	}
	for _, raw := range []string{"", "a b", strings.Repeat("a", 8193)} {
		if _, err := readToken(strings.NewReader(raw)); err == nil {
			t.Fatal("invalid stdin token accepted")
		}
	}
	if token, err := readToken(strings.NewReader("header.claims.signature\n")); err != nil || token != "header.claims.signature" {
		t.Fatal("stdin token", err)
	}
	for _, action := range []string{"hold", "release-hold", "dismiss", "resolve", "complete", "cancel", "evidence", "suspend", "unsuspend"} {
		args := []string{action, "--request-id", "1", "--reason", "investigation"}
		if action == "suspend" || action == "unsuspend" {
			args = []string{action, "--user-id", "2", "--reason", "why"}
		} else if action != "hold" && action != "release-hold" {
			args = append(args, "--report-id", "3")
		}
		o, err := parseOptions(args)
		if err != nil {
			t.Fatal(action, err)
		}
		s := &moderatorStub{}
		var out bytes.Buffer
		if err := dispatch(context.Background(), s, domain.Session{UserID: 4}, o, &out); err != nil || s.calls != 1 {
			t.Fatal("dispatch", err)
		}
		if action == "evidence" && !strings.Contains(out.String(), "Authorized evidence") {
			t.Fatal("explicit evidence command omitted output")
		}
		s.err = errors.New("failed")
		out.Reset()
		if err := dispatch(context.Background(), s, domain.Session{UserID: 4}, o, &out); err == nil || out.Len() != 0 {
			t.Fatal("failed command returned evidence")
		}
	}
}

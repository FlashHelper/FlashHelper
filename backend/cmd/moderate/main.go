// Command moderate uses verified application JWTs and transactional use cases.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"strings"
	"time"

	"FlashHelper/internal/config"
	"FlashHelper/internal/domain"
	authinfra "FlashHelper/internal/infra/auth"
	"FlashHelper/internal/infra/postgres"
	"FlashHelper/internal/usecase"
)

type options struct {
	limit                       int
	action                      string
	requestID, reportID, userID int64
	reason                      string
}

func parseOptions(args []string) (options, error) {
	var o options
	if len(args) == 0 {
		return o, fmt.Errorf("usage: moderate <queue|hold|release-hold|dismiss|resolve|complete|cancel|evidence|suspend|unsuspend> [flags]; JWT is read from stdin")
	}
	o.action = args[0]
	flags := flag.NewFlagSet("moderate", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	flags.Int64Var(&o.requestID, "request-id", 0, "request ID")
	flags.Int64Var(&o.reportID, "report-id", 0, "report ID")
	flags.Int64Var(&o.userID, "user-id", 0, "suspension target")
	flags.StringVar(&o.reason, "reason", "", "decision or access reason (required for hold, release, evidence and suspension)")
	flags.IntVar(&o.limit, "limit", 50, "pending report queue limit (1..100)")
	if err := flags.Parse(args[1:]); err != nil || flags.NArg() != 0 {
		return o, fmt.Errorf("invalid moderation arguments")
	}
	if o.action == "queue" {
		if o.requestID != 0 || o.reportID != 0 || o.userID != 0 || o.reason != "" || o.limit < 1 || o.limit > 100 {
			return o, fmt.Errorf("queue accepts only --limit 1..100")
		}
		return o, nil
	}
	if o.limit != 50 {
		return o, fmt.Errorf("--limit is only supported for queue")
	}
	if o.action == "suspend" || o.action == "unsuspend" {
		if o.userID < 1 || o.userID > domain.MaxID || o.requestID != 0 || o.reportID != 0 {
			return o, fmt.Errorf("suspend/unsuspend require only --user-id and --reason")
		}
		_, err := (domain.ModerationCommand{Action: "hold", Reason: o.reason}).Normalize()
		return o, err
	}
	if o.requestID < 1 || o.requestID > domain.MaxID || o.userID != 0 {
		return o, fmt.Errorf("request moderation requires --request-id and no --user-id")
	}
	if o.action == "evidence" {
		if o.reportID < 1 || o.reportID > domain.MaxID {
			return o, fmt.Errorf("evidence requires --report-id")
		}
		_, err := (domain.ModerationCommand{Action: "hold", Reason: o.reason}).Normalize()
		return o, err
	}
	_, err := (domain.ModerationCommand{Action: o.action, ReportID: o.reportID, Reason: o.reason}).Normalize()
	return o, err
}

func readToken(in io.Reader) (string, error) {
	encoded, err := io.ReadAll(io.LimitReader(in, 8193))
	if err != nil || len(encoded) > 8192 {
		return "", fmt.Errorf("read one JWT of at most 8192 bytes from stdin")
	}
	token := strings.TrimSpace(string(encoded))
	if len(strings.Fields(token)) != 1 {
		return "", fmt.Errorf("stdin must contain exactly one JWT")
	}
	return token, nil
}

type moderatorService interface {
	Pending(context.Context, domain.Session, int) ([]domain.PendingReport, error)
	Act(context.Context, domain.Session, int64, domain.ModerationCommand) error
	Evidence(context.Context, domain.Session, int64, int64, string) ([]domain.EvidenceMessage, error)
	Suspend(context.Context, domain.Session, int64, bool, string) error
}

type pendingReportOutput struct {
	ID        int64     `json:"id"`
	RequestID int64     `json:"request_id"`
	Status    string    `json:"status"`
	Blocks    bool      `json:"blocks_settlement"`
	CreatedAt time.Time `json:"created_at"`
}

func dispatch(ctx context.Context, service moderatorService, session domain.Session, o options, out io.Writer) error {
	switch o.action {
	case "queue":
		pending, err := service.Pending(ctx, session, o.limit)
		if err != nil {
			return err
		}
		rows := make([]pendingReportOutput, 0, len(pending))
		for _, p := range pending {
			rows = append(rows, pendingReportOutput{p.ID, p.RequestID, p.Status, p.BlocksSettlement, p.CreatedAt.UTC()})
		}
		return json.NewEncoder(out).Encode(rows)
	case "evidence":
		evidence, err := service.Evidence(ctx, session, o.requestID, o.reportID, o.reason)
		if err != nil {
			return err
		}
		return json.NewEncoder(out).Encode(evidence)
	case "suspend", "unsuspend":
		return service.Suspend(ctx, session, o.userID, o.action == "suspend", o.reason)
	default:
		return service.Act(ctx, session, o.requestID, domain.ModerationCommand{Action: o.action, ReportID: o.reportID, Reason: o.reason})
	}
}

func execute(args []string, in io.Reader, out io.Writer) error {
	o, err := parseOptions(args)
	if err != nil {
		return err
	}
	token, err := readToken(in)
	if err != nil {
		return err
	}
	cfg, err := config.LoadConfig()
	if err != nil {
		return err
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	pool, cleanup, err := postgres.NewDB(ctx, cfg)
	if err != nil {
		return err
	}
	defer cleanup()
	tx := postgres.NewTransactions(pool)
	auth := usecase.NewAuth(nil, authinfra.NewTokens(cfg, time.Now), postgres.NewUsers(pool), tx, time.Now)
	session, err := auth.Authenticate(ctx, token)
	if err == nil {
		life := usecase.NewLifecycle(postgres.NewRequestLookup(pool), tx, time.Now)
		err = dispatch(ctx, usecase.NewModeration(life), session, o, out)
	}
	if err != nil {
		var business *domain.Error
		if errors.As(err, &business) {
			return fmt.Errorf("%s: %s", business.Code, business.Message)
		}
		return fmt.Errorf("moderation failed; check database availability and permissions; no evidence or successful result was returned")
	}
	if o.action != "evidence" && o.action != "queue" {
		_, err = fmt.Fprintln(out, "Moderation action completed.")
	}
	return err
}

func main() {
	if err := execute(os.Args[1:], os.Stdin, os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

package kernel_test

import (
	"context"
	"errors"
	"testing"

	"github.com/nexssp/kernel/action"

	"github.com/nexssp/cost"
	kernelcost "github.com/nexssp/cost/adapters/kernel"
)

type reportedResult struct {
	cost int64
}

func (r reportedResult) CostMicros() int64 {
	return r.cost
}

func TestGuardActionSuccessWithReporter(t *testing.T) {
	ledger := cost.NewLedger(100_000, cost.USD)
	act := action.New("orders.checkout", func(_ context.Context, _ string) (reportedResult, error) {
		return reportedResult{cost: 30_000}, nil
	}).
		AnyHook(kernelcost.GuardAction(ledger, 50_000)).
		Build()

	res, err := act.Do(context.Background(), "input")
	if err != nil {
		t.Fatalf("unexpected action failure: %v", err)
	}

	if res.cost != 30_000 {
		t.Fatalf("unexpected result cost: %d", res.cost)
	}

	if ledger.UsedMicros() != 30_000 || ledger.SpentMicros() != 30_000 {
		t.Fatalf("used=%d spent=%d", ledger.UsedMicros(), ledger.SpentMicros())
	}

	entries := ledger.Entries()
	if len(entries) != 1 {
		t.Fatalf("expected 1 audit event, got %d", len(entries))
	}
	if entries[0].Domain != "orders" || entries[0].Operation != "checkout" {
		t.Fatalf("unexpected event routing: domain=%s op=%s", entries[0].Domain, entries[0].Operation)
	}
}

func TestGuardActionFailureReleasesReservation(t *testing.T) {
	ledger := cost.NewLedger(100_000, cost.USD)
	act := action.New("orders.fail", func(_ context.Context, _ string) (string, error) {
		return "", errors.New("database down")
	}).
		AnyHook(kernelcost.GuardAction(ledger, 50_000)).
		Build()

	_, err := act.Do(context.Background(), "input")
	if err == nil {
		t.Fatal("expected action error")
	}

	if ledger.UsedMicros() != 0 || ledger.SpentMicros() != 0 {
		t.Fatalf("expected reservation release, used=%d spent=%d", ledger.UsedMicros(), ledger.SpentMicros())
	}
}

func TestGuardActionPanicReleasesReservation(t *testing.T) {
	ledger := cost.NewLedger(100_000, cost.USD)

	act := action.New("orders.crash", func(_ context.Context, _ string) (string, error) {
		panic("fatal unhandled condition")
	}).
		AnyHook(kernelcost.GuardAction(ledger, 50_000)).
		Build()

	// Kernel action wyłapuje panikę przez wewnętrzny recover(),
	// uruchamia zarejestrowany hook OnPanic (który zwalnia rezerwację) i zwraca błąd z akcji.
	_, err := act.Do(context.Background(), "input")
	if err == nil {
		t.Fatal("expected error from panicked action")
	}

	// Gwarancja biznesowa: rezerwacja MUSI zostać natychmiast zwolniona
	if ledger.UsedMicros() != 0 || ledger.SpentMicros() != 0 {
		t.Fatalf("expected reservation release on panic, used=%d spent=%d", ledger.UsedMicros(), ledger.SpentMicros())
	}
}

func TestGuardActionDirectHookPanicSafety(t *testing.T) {
	// Testujemy hook OnPanic bezpośrednio, weryfikując odporność samego hooka
	// bez względu na to, co nadrzędny framework robi z paniką.
	ledger := cost.NewLedger(100_000, cost.USD)
	hook := kernelcost.GuardAction(ledger, 40_000)

	ctx, err := hook.Before(context.Background(), nil, nil)
	if err != nil {
		t.Fatal(err)
	}

	if ledger.UsedMicros() != 40_000 {
		t.Fatalf("expected 40000 reserved, got %d", ledger.UsedMicros())
	}

	// Bezpośrednie wywołanie OnPanic symulujące obsługę błędu krytycznego
	hook.OnPanic(ctx, nil, "panic payload", nil)

	if ledger.UsedMicros() != 0 {
		t.Fatalf("expected 0 used after OnPanic, got %d", ledger.UsedMicros())
	}
}

func TestGuardActionCancelReleasesReservation(t *testing.T) {
	ledger := cost.NewLedger(100_000, cost.USD)
	ctx, cancel := context.WithCancel(context.Background())

	act := action.New("orders.cancel", func(ctx context.Context, _ string) (string, error) {
		cancel() // Anulujemy kontekst w trakcie działania akcji
		return "", ctx.Err()
	}).
		AnyHook(kernelcost.GuardAction(ledger, 50_000)).
		Build()

	_, _ = act.Do(ctx, "input")

	if ledger.UsedMicros() != 0 || ledger.SpentMicros() != 0 {
		t.Fatalf("expected reservation release on cancel, used=%d spent=%d", ledger.UsedMicros(), ledger.SpentMicros())
	}
}

func TestGuardActionNilMetaSafety(t *testing.T) {
	ledger := cost.NewLedger(100_000, cost.USD)
	hook := kernelcost.GuardAction(ledger, 20_000)

	ctx, err := hook.Before(context.Background(), nil, nil)
	if err != nil {
		t.Fatal(err)
	}

	hook.After(ctx, nil, reportedResult{cost: 10_000}, nil, nil)

	if ledger.UsedMicros() != 10_000 {
		t.Fatalf("expected used=10000, got %d", ledger.UsedMicros())
	}

	entries := ledger.Entries()
	if len(entries) != 1 {
		t.Fatalf("expected 1 entry, got %d", len(entries))
	}
	if entries[0].Domain != "action" || entries[0].Operation != "action" {
		t.Fatalf("expected fallback domain/op 'action', got %s.%s", entries[0].Domain, entries[0].Operation)
	}
}

type knownReportedResult struct {
	cost  int64
	known bool
}

func (r knownReportedResult) CostMicros() int64 { return r.cost }
func (r knownReportedResult) CostKnown() bool   { return r.known }

func TestGuardActionUnknownPriceKeepsReservationEstimate(t *testing.T) {
	ledger := cost.NewLedger(100_000, cost.USD)
	act := action.New("orders.checkout", func(_ context.Context, _ string) (knownReportedResult, error) {
		return knownReportedResult{cost: 0, known: false}, nil
	}).
		AnyHook(kernelcost.GuardAction(ledger, 50_000)).
		Build()

	if _, err := act.Do(context.Background(), "input"); err != nil {
		t.Fatalf("unexpected action failure: %v", err)
	}
	if ledger.SpentMicros() != 50_000 {
		t.Fatalf("unknown price spent = %d, want the reservation estimate 50000", ledger.SpentMicros())
	}
	entries := ledger.Entries()
	if len(entries) != 1 || entries[0].CostMicros != 50_000 {
		t.Fatalf("unknown price entries = %+v, want one estimate-sized entry", entries)
	}
}

func TestGuardActionKnownReportedCostSettlesActual(t *testing.T) {
	ledger := cost.NewLedger(100_000, cost.USD)
	act := action.New("orders.checkout", func(_ context.Context, _ string) (knownReportedResult, error) {
		return knownReportedResult{cost: 30_000, known: true}, nil
	}).
		AnyHook(kernelcost.GuardAction(ledger, 50_000)).
		Build()

	if _, err := act.Do(context.Background(), "input"); err != nil {
		t.Fatalf("unexpected action failure: %v", err)
	}
	if ledger.SpentMicros() != 30_000 {
		t.Fatalf("known reported cost spent = %d, want 30000", ledger.SpentMicros())
	}
}

func TestGuardActionKnownExplicitFreeSettlesZero(t *testing.T) {
	ledger := cost.NewLedger(100_000, cost.USD)
	act := action.New("orders.checkout", func(_ context.Context, _ string) (knownReportedResult, error) {
		return knownReportedResult{cost: 0, known: true}, nil
	}).
		AnyHook(kernelcost.GuardAction(ledger, 50_000)).
		Build()

	if _, err := act.Do(context.Background(), "input"); err != nil {
		t.Fatalf("unexpected action failure: %v", err)
	}
	if ledger.SpentMicros() != 0 {
		t.Fatalf("explicitly free known price spent = %d, want 0", ledger.SpentMicros())
	}
	if entries := ledger.Entries(); len(entries) != 0 {
		t.Fatalf("explicitly free entries = %+v, want none", entries)
	}
}

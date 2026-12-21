package nexssflow

import (
	"context"
	"testing"

	"github.com/nexssp/cost"
)

// typedSettlementResult is a JSON-object typed action result (struct), not a
// map, so it exercises typed-Reporter settlement through quotaMiddleware.
type typedSettlementResult struct {
	Content string `json:"content"`
	Micros  int64  `json:"micros"`
	Known   bool   `json:"known"`
}

func (r typedSettlementResult) CostMicros() int64 { return r.Micros }
func (r typedSettlementResult) CostKnown() bool   { return r.Known }

func TestWalletMiddlewareUnknownPriceSettlesEstimateForTypedResult(t *testing.T) {
	backend := &fakeReserver{reservation: &fakeReservation{}}
	store := testWalletStore(backend)
	got, err := store.quotaMiddleware(estimateSpec{literal: 200_000}, "pipeline.paid")(
		func(context.Context, any) (any, error) {
			return typedSettlementResult{Content: "answer", Micros: 0, Known: false}, nil
		},
	)(context.Background(), walletRequest())
	if err != nil {
		t.Fatalf("unknown price middleware error: %v", err)
	}
	result, ok := got.(map[string]any)
	if !ok {
		t.Fatalf("result type = %T, want map[string]any with quota fields", got)
	}
	if result["content"] != "answer" {
		t.Fatalf("result lost typed fields: %#v", result)
	}
	if backend.reservation.committed != 200_000 {
		t.Fatalf("unknown price committed = %d, want estimate 200000", backend.reservation.committed)
	}
	if result["quota_cost_source"] != string(cost.SettlementEstimateUnknownPrice) {
		t.Fatalf("quota_cost_source = %#v, want %q", result["quota_cost_source"], cost.SettlementEstimateUnknownPrice)
	}
	if result["quota_state"] != "wallet_charged" || result["quota_reserved"] != true {
		t.Fatalf("quota state = %#v", result)
	}
}

func TestWalletMiddlewareKnownReportedPriceSettlesActualForTypedResult(t *testing.T) {
	backend := &fakeReserver{reservation: &fakeReservation{}}
	store := testWalletStore(backend)
	got, err := store.quotaMiddleware(estimateSpec{literal: 200_000}, "pipeline.paid")(
		func(context.Context, any) (any, error) {
			return typedSettlementResult{Content: "answer", Micros: 12_345, Known: true}, nil
		},
	)(context.Background(), walletRequest())
	if err != nil {
		t.Fatalf("known price middleware error: %v", err)
	}
	result, ok := got.(map[string]any)
	if !ok {
		t.Fatalf("result type = %T, want map[string]any with quota fields", got)
	}
	if backend.reservation.committed != 12_345 {
		t.Fatalf("known price committed = %d, want 12345", backend.reservation.committed)
	}
	if result["quota_cost_source"] != string(cost.SettlementReported) {
		t.Fatalf("quota_cost_source = %#v, want %q", result["quota_cost_source"], cost.SettlementReported)
	}
}

func TestWalletMiddlewareMapResultRecordsEstimateSource(t *testing.T) {
	backend := &fakeReserver{reservation: &fakeReservation{}}
	store := testWalletStore(backend)
	got, err := store.quotaMiddleware(estimateSpec{literal: 200_000}, "pipeline.paid")(
		func(context.Context, any) (any, error) {
			return map[string]any{"content": "answer"}, nil
		},
	)(context.Background(), walletRequest())
	if err != nil {
		t.Fatalf("map result middleware error: %v", err)
	}
	result, ok := got.(map[string]any)
	if !ok {
		t.Fatalf("result type = %T, want map[string]any", got)
	}
	if result["quota_cost_source"] != string(cost.SettlementEstimateNoReporter) {
		t.Fatalf("quota_cost_source = %#v, want %q", result["quota_cost_source"], cost.SettlementEstimateNoReporter)
	}
}

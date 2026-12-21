package cost

// KnownReporter is an optional extension of Reporter for action results that
// can distinguish a resolved price (including an explicit free price) from an
// unknown price. Results that do not implement KnownReporter keep the existing
// Reporter semantics: the reported amount is authoritative.
type KnownReporter interface {
	Reporter
	CostKnown() bool
}

// SettlementSource identifies how a successful action's committed cost was
// chosen.
type SettlementSource string

const (
	// SettlementReported is a cost reported by the action result.
	SettlementReported SettlementSource = "reported"
	// SettlementEstimateNoReporter is the caller's reservation estimate because
	// the action result does not report cost.
	SettlementEstimateNoReporter SettlementSource = "estimate_no_reporter"
	// SettlementEstimateUnknownPrice is the caller's reservation estimate
	// because a KnownReporter could not resolve its price. Unknown pricing
	// never settles to zero.
	SettlementEstimateUnknownPrice SettlementSource = "estimate_unknown_price"
)

// ResolveSettlement returns the amount to commit for a successful action and
// how that amount was chosen. A result that cannot resolve its price never
// settles to zero: the caller's reservation estimate stays committed. A plain
// Reporter remains authoritative; only a KnownReporter that explicitly reports
// CostKnown() == false falls back to the estimate.
func ResolveSettlement(estimateMicros int64, result any) (int64, SettlementSource) {
	if estimateMicros < 0 {
		estimateMicros = 0
	}
	reporter, ok := result.(Reporter)
	if !ok {
		return estimateMicros, SettlementEstimateNoReporter
	}
	if known, ok := result.(KnownReporter); ok && !known.CostKnown() {
		return estimateMicros, SettlementEstimateUnknownPrice
	}
	return max(reporter.CostMicros(), 0), SettlementReported
}

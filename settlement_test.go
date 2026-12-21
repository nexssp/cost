package cost

import "testing"

type plainSettlementReporter int64

func (p plainSettlementReporter) CostMicros() int64 { return int64(p) }

type knownSettlementReporter struct {
	micros int64
	known  bool
}

func (k knownSettlementReporter) CostMicros() int64 { return k.micros }
func (k knownSettlementReporter) CostKnown() bool   { return k.known }

func TestResolveSettlement(t *testing.T) {
	for _, test := range []struct {
		name       string
		estimate   int64
		result     any
		wantAmount int64
		wantSource SettlementSource
	}{
		{"no reporter keeps estimate", 1000, map[string]any{}, 1000, SettlementEstimateNoReporter},
		{"nil result keeps estimate", 1000, nil, 1000, SettlementEstimateNoReporter},
		{"legacy reporter is authoritative", 1000, plainSettlementReporter(250), 250, SettlementReported},
		{"legacy reporter explicit zero is authoritative", 1000, plainSettlementReporter(0), 0, SettlementReported},
		{"legacy reporter cannot go negative", 1000, plainSettlementReporter(-5), 0, SettlementReported},
		{"known reporter supplies actual", 1000, knownSettlementReporter{micros: 250, known: true}, 250, SettlementReported},
		{"known reporter explicit free price settles zero", 1000, knownSettlementReporter{micros: 0, known: true}, 0, SettlementReported},
		{"unknown price keeps estimate", 1000, knownSettlementReporter{micros: 0, known: false}, 1000, SettlementEstimateUnknownPrice},
		{"unknown price does not settle reported zero", 1000, knownSettlementReporter{micros: 0, known: false}, 1000, SettlementEstimateUnknownPrice},
		{"negative estimate is clamped", -10, map[string]any{}, 0, SettlementEstimateNoReporter},
	} {
		t.Run(test.name, func(t *testing.T) {
			amount, source := ResolveSettlement(test.estimate, test.result)
			if amount != test.wantAmount || source != test.wantSource {
				t.Fatalf("ResolveSettlement(%d, %T) = (%d, %q), want (%d, %q)", test.estimate, test.result, amount, source, test.wantAmount, test.wantSource)
			}
		})
	}
}

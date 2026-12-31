package anomaly

import (
	"testing"
	"time"
)

func TestEvaluate_NormalReading_NotFlagged(t *testing.T) {
	r := Reading{Metric: MetricVibrationMMs, Value: 3.0, RecordedAt: time.Now()}
	res := Evaluate(r, History{})

	if res.Flagged {
		t.Fatalf("expected a normal vibration reading not to be flagged, got %+v", res)
	}
}

func TestEvaluate_ExcessiveVibration_Flags(t *testing.T) {
	r := Reading{Metric: MetricVibrationMMs, Value: 20.0, RecordedAt: time.Now()}
	res := Evaluate(r, History{})

	if !res.Flagged || len(res.TriggeredRules) != 1 || res.TriggeredRules[0] != RuleExcessiveVibration {
		t.Fatalf("expected only %q triggered, got %+v", RuleExcessiveVibration, res)
	}
}

func TestEvaluate_ExcessiveTilt_Flags(t *testing.T) {
	r := Reading{Metric: MetricTiltDegrees, Value: 2.5, RecordedAt: time.Now()}
	res := Evaluate(r, History{})

	if !res.Flagged || res.TriggeredRules[0] != RuleExcessiveTilt {
		t.Fatalf("expected %q triggered, got %+v", RuleExcessiveTilt, res)
	}
}

func TestEvaluate_ExcessiveStrain_Flags(t *testing.T) {
	r := Reading{Metric: MetricStrainMicrostrain, Value: 2500.0, RecordedAt: time.Now()}
	res := Evaluate(r, History{})

	if !res.Flagged || res.TriggeredRules[0] != RuleExcessiveStrain {
		t.Fatalf("expected %q triggered, got %+v", RuleExcessiveStrain, res)
	}
}

func TestEvaluate_TemperatureHasNoThresholdRule(t *testing.T) {
	// Temperature is tracked but has no fixed-threshold rule of its own;
	// only the rate-of-change rule can flag it.
	r := Reading{Metric: MetricTemperatureC, Value: 500.0, RecordedAt: time.Now()}
	res := Evaluate(r, History{})

	if res.Flagged {
		t.Fatalf("temperature alone should never trigger a threshold rule, got %+v", res)
	}
}

func TestEvaluate_RapidChange_FlagsWithinWindow(t *testing.T) {
	now := time.Now()
	prev := Reading{Metric: MetricVibrationMMs, Value: 4.0, RecordedAt: now.Add(-10 * time.Second)}
	r := Reading{Metric: MetricVibrationMMs, Value: 1.0, RecordedAt: now} // dropped 75%

	res := Evaluate(r, History{PreviousReading: &prev})

	found := false
	for _, rule := range res.TriggeredRules {
		if rule == RuleRapidChange {
			found = true
		}
	}
	if !found {
		t.Fatalf("expected %q among triggered rules, got %+v", RuleRapidChange, res)
	}
}

func TestEvaluate_RapidChange_IgnoredOutsideWindow(t *testing.T) {
	now := time.Now()
	prev := Reading{Metric: MetricVibrationMMs, Value: 4.0, RecordedAt: now.Add(-5 * time.Minute)}
	r := Reading{Metric: MetricVibrationMMs, Value: 1.0, RecordedAt: now}

	res := Evaluate(r, History{PreviousReading: &prev})

	for _, rule := range res.TriggeredRules {
		if rule == RuleRapidChange {
			t.Fatalf("a change 5 minutes apart is outside the rapid-change window, got %+v", res)
		}
	}
}

func TestEvaluate_RapidChange_IgnoredForDifferentMetric(t *testing.T) {
	now := time.Now()
	prev := Reading{Metric: MetricTiltDegrees, Value: 4.0, RecordedAt: now.Add(-10 * time.Second)}
	r := Reading{Metric: MetricVibrationMMs, Value: 1.0, RecordedAt: now}

	res := Evaluate(r, History{PreviousReading: &prev})

	for _, rule := range res.TriggeredRules {
		if rule == RuleRapidChange {
			t.Fatalf("previous reading was a different metric, rate-of-change must not apply, got %+v", res)
		}
	}
}

func TestEvaluate_NoPreviousReading_RapidChangeNeverTriggers(t *testing.T) {
	r := Reading{Metric: MetricVibrationMMs, Value: 1.0, RecordedAt: time.Now()}
	res := Evaluate(r, History{PreviousReading: nil})

	if res.Flagged {
		t.Fatalf("with no history, only threshold rules can fire; this reading is under threshold, got %+v", res)
	}
}

func TestEvaluate_CombinedRules_BothAppearInTriggeredRules(t *testing.T) {
	now := time.Now()
	prev := Reading{Metric: MetricVibrationMMs, Value: 2.0, RecordedAt: now.Add(-5 * time.Second)}
	r := Reading{Metric: MetricVibrationMMs, Value: 20.0, RecordedAt: now} // over threshold AND a big jump

	res := Evaluate(r, History{PreviousReading: &prev})

	want := map[string]bool{RuleExcessiveVibration: true, RuleRapidChange: true}
	for _, rule := range res.TriggeredRules {
		delete(want, rule)
	}
	if len(want) != 0 {
		t.Fatalf("missing expected rules: %v (got %v)", want, res.TriggeredRules)
	}
}

// Package anomaly implements deterministic, rule-based anomaly
// detection for structural sensor readings. No ML model: every rule is
// a fixed, explainable threshold, which is what a structural engineer
// reviewing an alert actually wants to see.
package anomaly

import "time"

type Metric string

const (
	MetricStrainMicrostrain Metric = "strain_microstrain"
	MetricVibrationMMs      Metric = "vibration_mm_s"
	MetricTiltDegrees       Metric = "tilt_degrees"
	MetricTemperatureC      Metric = "temperature_c"
)

type Reading struct {
	SensorID    string
	StructureID string
	Metric      Metric
	Value       float64
	RecordedAt  time.Time
}

// History is the context Evaluate needs beyond the reading itself:
// the same sensor's previous reading, if any, for the rate-of-change rule.
type History struct {
	PreviousReading *Reading
}

const (
	RuleExcessiveVibration = "excessive_vibration"
	RuleExcessiveTilt      = "excessive_tilt"
	RuleExcessiveStrain    = "excessive_strain"
	RuleRapidChange        = "rapid_change"
)

const (
	vibrationThresholdMMs      = 15.0
	tiltThresholdDegrees       = 2.0
	strainThresholdMicrostrain = 2000.0
	rapidChangeFraction        = 0.5
	rapidChangeWindow          = 60 * time.Second
)

type Result struct {
	TriggeredRules []string
	Flagged        bool
}

func Evaluate(r Reading, h History) Result {
	res := Result{TriggeredRules: []string{}}

	switch r.Metric {
	case MetricVibrationMMs:
		if r.Value > vibrationThresholdMMs {
			res.TriggeredRules = append(res.TriggeredRules, RuleExcessiveVibration)
		}
	case MetricTiltDegrees:
		if r.Value > tiltThresholdDegrees {
			res.TriggeredRules = append(res.TriggeredRules, RuleExcessiveTilt)
		}
	case MetricStrainMicrostrain:
		if r.Value > strainThresholdMicrostrain {
			res.TriggeredRules = append(res.TriggeredRules, RuleExcessiveStrain)
		}
	}

	if isRapidChange(r, h) {
		res.TriggeredRules = append(res.TriggeredRules, RuleRapidChange)
	}

	res.Flagged = len(res.TriggeredRules) > 0
	return res
}

// isRapidChange flags a same-metric reading from the same sensor that
// moved by more than rapidChangeFraction within rapidChangeWindow — a
// common signature of either a real structural event or a failing
// sensor, either of which is worth a human looking at.
func isRapidChange(r Reading, h History) bool {
	prev := h.PreviousReading
	if prev == nil || prev.Metric != r.Metric || prev.Value == 0 {
		return false
	}
	if r.RecordedAt.Sub(prev.RecordedAt) > rapidChangeWindow {
		return false
	}
	delta := r.Value - prev.Value
	if delta < 0 {
		delta = -delta
	}
	return delta > rapidChangeFraction*absFloat(prev.Value)
}

func absFloat(v float64) float64 {
	if v < 0 {
		return -v
	}
	return v
}

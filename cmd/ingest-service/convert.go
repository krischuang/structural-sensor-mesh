package main

import (
	"github.com/krischuang/structural-sensor-mesh/internal/anomaly"

	sensormeshv1 "github.com/krischuang/structural-sensor-mesh/gen/sensormesh/v1"
)

func metricFromProto(m sensormeshv1.MetricType) anomaly.Metric {
	switch m {
	case sensormeshv1.MetricType_METRIC_TYPE_STRAIN_MICROSTRAIN:
		return anomaly.MetricStrainMicrostrain
	case sensormeshv1.MetricType_METRIC_TYPE_VIBRATION_MM_S:
		return anomaly.MetricVibrationMMs
	case sensormeshv1.MetricType_METRIC_TYPE_TILT_DEGREES:
		return anomaly.MetricTiltDegrees
	case sensormeshv1.MetricType_METRIC_TYPE_TEMPERATURE_C:
		return anomaly.MetricTemperatureC
	default:
		return ""
	}
}

func metricToProto(m string) sensormeshv1.MetricType {
	switch anomaly.Metric(m) {
	case anomaly.MetricStrainMicrostrain:
		return sensormeshv1.MetricType_METRIC_TYPE_STRAIN_MICROSTRAIN
	case anomaly.MetricVibrationMMs:
		return sensormeshv1.MetricType_METRIC_TYPE_VIBRATION_MM_S
	case anomaly.MetricTiltDegrees:
		return sensormeshv1.MetricType_METRIC_TYPE_TILT_DEGREES
	case anomaly.MetricTemperatureC:
		return sensormeshv1.MetricType_METRIC_TYPE_TEMPERATURE_C
	default:
		return sensormeshv1.MetricType_METRIC_TYPE_UNSPECIFIED
	}
}

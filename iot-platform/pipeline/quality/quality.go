// Package quality provides type-safe helpers for CanonicalBatch quality bitmasks.
package quality

import (
	telemetryv1 "github.com/WenshuaiDev/jl-cloud/iot-platform/contracts/gen/go/iot/telemetry/v1"
)

type Flag uint64

const (
	Valid          Flag = Flag(telemetryv1.QualityFlag_QUALITY_FLAG_VALID)
	InvalidFormat  Flag = Flag(telemetryv1.QualityFlag_QUALITY_FLAG_INVALID_FORMAT)
	TypeMismatch   Flag = Flag(telemetryv1.QualityFlag_QUALITY_FLAG_TYPE_MISMATCH)
	OutOfRange     Flag = Flag(telemetryv1.QualityFlag_QUALITY_FLAG_OUT_OF_RANGE)
	UnitUnknown    Flag = Flag(telemetryv1.QualityFlag_QUALITY_FLAG_UNIT_UNKNOWN)
	UnknownChannel Flag = Flag(telemetryv1.QualityFlag_QUALITY_FLAG_UNKNOWN_CHANNEL)
	Missing        Flag = Flag(telemetryv1.QualityFlag_QUALITY_FLAG_MISSING)
	Late           Flag = Flag(telemetryv1.QualityFlag_QUALITY_FLAG_LATE)
	Retransmitted  Flag = Flag(telemetryv1.QualityFlag_QUALITY_FLAG_RETRANSMITTED)
	Replayed       Flag = Flag(telemetryv1.QualityFlag_QUALITY_FLAG_REPLAYED)
	OutOfOrder     Flag = Flag(telemetryv1.QualityFlag_QUALITY_FLAG_OUT_OF_ORDER)
	Duplicate      Flag = Flag(telemetryv1.QualityFlag_QUALITY_FLAG_DUPLICATE)
	Conflict       Flag = Flag(telemetryv1.QualityFlag_QUALITY_FLAG_CONFLICT)
	TimeFutureSkew Flag = Flag(telemetryv1.QualityFlag_QUALITY_FLAG_TIME_FUTURE_SKEW)
	TimeDrift      Flag = Flag(telemetryv1.QualityFlag_QUALITY_FLAG_TIME_DRIFT)
	TimeInferred   Flag = Flag(telemetryv1.QualityFlag_QUALITY_FLAG_TIME_INFERRED)
	TimeMissing    Flag = Flag(telemetryv1.QualityFlag_QUALITY_FLAG_TIME_MISSING)
	Estimated      Flag = Flag(telemetryv1.QualityFlag_QUALITY_FLAG_ESTIMATED)
	Suspect        Flag = Flag(telemetryv1.QualityFlag_QUALITY_FLAG_SUSPECT)
)

var ordered = []struct {
	flag Flag
	name string
}{
	{Valid, "VALID"},
	{InvalidFormat, "INVALID_FORMAT"},
	{TypeMismatch, "TYPE_MISMATCH"},
	{OutOfRange, "OUT_OF_RANGE"},
	{UnitUnknown, "UNIT_UNKNOWN"},
	{UnknownChannel, "UNKNOWN_CHANNEL"},
	{Missing, "MISSING"},
	{Late, "LATE"},
	{Retransmitted, "RETRANSMITTED"},
	{Replayed, "REPLAYED"},
	{OutOfOrder, "OUT_OF_ORDER"},
	{Duplicate, "DUPLICATE"},
	{Conflict, "CONFLICT"},
	{TimeFutureSkew, "TIME_FUTURE_SKEW"},
	{TimeDrift, "TIME_DRIFT"},
	{TimeInferred, "TIME_INFERRED"},
	{TimeMissing, "TIME_MISSING"},
	{Estimated, "ESTIMATED"},
	{Suspect, "SUSPECT"},
}

func Add(mask uint64, flags ...Flag) uint64 {
	for _, flag := range flags {
		mask |= uint64(flag)
	}
	return mask
}

func Has(mask uint64, flag Flag) bool { return mask&uint64(flag) != 0 }

func IsClean(mask uint64) bool { return mask == 0 || mask == uint64(Valid) }

func Names(mask uint64) []string {
	names := make([]string, 0, 4)
	for _, item := range ordered {
		if Has(mask, item.flag) {
			names = append(names, item.name)
		}
	}
	return names
}

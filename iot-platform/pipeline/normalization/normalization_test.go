package normalization

import (
	"testing"
	"time"

	telemetryv1 "github.com/WenshuaiDev/jl-cloud/iot-platform/contracts/gen/go/iot/telemetry/v1"
	"github.com/WenshuaiDev/jl-cloud/iot-platform/pipeline/quality"
	"google.golang.org/protobuf/types/known/timestamppb"
)

func TestFillIngestTimeOnlySetsMissingBatchTime(t *testing.T) {
	now := time.Unix(123, 456)
	point := &telemetryv1.CanonicalPoint{}
	batch := &telemetryv1.CanonicalBatch{Points: []*telemetryv1.CanonicalPoint{point}}

	FillIngestTime(batch, now)
	FillIngestTime(batch, now.Add(time.Hour))
	if got := batch.GetIngestTime().AsTime(); !got.Equal(now) {
		t.Errorf("ingest time = %v, want %v", got, now)
	}
	if point.GetEventTime() != nil || point.GetQualityMask() != 0 {
		t.Errorf("unexpected change to point: %v", point)
	}
}

func TestMarkMissingEventTimesPreservesTimesAndExistingFlags(t *testing.T) {
	eventTime := timestamppb.New(time.Unix(123, 456))
	flag := uint64(quality.Retransmitted)
	timed := &telemetryv1.CanonicalPoint{EventTime: eventTime, QualityMask: flag}
	missing := &telemetryv1.CanonicalPoint{QualityMask: flag}

	MarkMissingEventTimes([]*telemetryv1.CanonicalPoint{timed, nil, missing})
	if timed.GetEventTime() != eventTime || timed.GetQualityMask() != flag {
		t.Errorf("unexpected change to timestamped point: %v", timed)
	}
	if missing.GetEventTime() != nil || missing.GetQualityMask() != flag|uint64(quality.TimeMissing) {
		t.Errorf("expected original flag plus TIME_MISSING and no inferred time, got %v", missing)
	}
}

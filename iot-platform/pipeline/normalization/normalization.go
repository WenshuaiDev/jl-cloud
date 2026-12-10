// Package normalization contains pure canonical telemetry normalization helpers.
package normalization

import (
	"time"

	telemetryv1 "github.com/WenshuaiDev/jl-cloud/iot-platform/contracts/gen/go/iot/telemetry/v1"
	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/WenshuaiDev/jl-cloud/iot-platform/pipeline/quality"
)

// FillIngestTime sets the batch ingest time if it is absent.
func FillIngestTime(batch *telemetryv1.CanonicalBatch, now time.Time) {
	if batch == nil || batch.IngestTime != nil {
		return
	}
	batch.IngestTime = timestamppb.New(now.UTC())
}

// MarkMissingEventTimes flags points without an event time; it does not infer one.
func MarkMissingEventTimes(points []*telemetryv1.CanonicalPoint) {
	for _, point := range points {
		if point == nil || point.GetEventTime() != nil {
			continue
		}
		point.QualityMask = quality.Add(point.GetQualityMask(), quality.TimeMissing)
	}
}

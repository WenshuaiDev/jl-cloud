// Package normalization contains pure canonical telemetry normalization helpers.
package normalization

import (
	"time"

	telemetryv1 "github.com/WenshuaiDev/jl-cloud/iot-platform/contracts/gen/go/iot/telemetry/v1"
	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/WenshuaiDev/jl-cloud/iot-platform/pipeline/quality"
)

// FillIngestTime sets batch ingest time when absent and marks points without
// event time as TIME_MISSING. It deliberately does not infer device time.
func FillIngestTime(batch *telemetryv1.CanonicalBatch, now time.Time) {
	if batch == nil {
		return
	}
	if batch.IngestTime == nil {
		batch.IngestTime = timestamppb.New(now.UTC())
	}
	for _, point := range batch.GetPoints() {
		if point.GetEventTime() == nil {
			point.QualityMask = quality.Add(point.GetQualityMask(), quality.TimeMissing)
		}
	}
}

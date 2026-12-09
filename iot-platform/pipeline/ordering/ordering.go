// Package ordering provides deterministic ordering helpers for canonical points.
package ordering

import (
	"sort"

	telemetryv1 "github.com/WenshuaiDev/jl-cloud/iot-platform/contracts/gen/go/iot/telemetry/v1"
)

func SortPoints(points []*telemetryv1.CanonicalPoint) {
	eventTime := func(point *telemetryv1.CanonicalPoint) int64 {
		if point.GetEventTime() == nil {
			return 0
		}
		return point.GetEventTime().AsTime().UnixNano()
	}
	sort.SliceStable(points, func(i, j int) bool {
		left := eventTime(points[i])
		right := eventTime(points[j])
		if left != right {
			return left < right
		}
		if points[i].GetSequenceNo() != points[j].GetSequenceNo() {
			return points[i].GetSequenceNo() < points[j].GetSequenceNo()
		}
		return points[i].GetMessageId() < points[j].GetMessageId()
	})
}

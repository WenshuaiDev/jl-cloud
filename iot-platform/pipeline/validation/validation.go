// Package validation validates canonical telemetry without infrastructure dependencies.
package validation

import (
	"fmt"

	telemetryv1 "github.com/WenshuaiDev/jl-cloud/iot-platform/contracts/gen/go/iot/telemetry/v1"
)

func ValidateBatch(batch *telemetryv1.CanonicalBatch) error {
	if batch == nil {
		return fmt.Errorf("batch is required")
	}
	for field, value := range map[string]string{
		"batch_id":         batch.GetBatchId(),
		"envelope_version": batch.GetEnvelopeVersion(),
		"tenant_id":        batch.GetTenantId(),
		"namespace":        batch.GetNamespace(),
		"device_id":        batch.GetDeviceId(),
		"schema_version":   batch.GetSchemaVersion(),
		"ingest_time":      "",
	} {
		if field != "ingest_time" && value == "" {
			return fmt.Errorf("%s is required", field)
		}
	}
	if batch.GetIngestTime() == nil {
		return fmt.Errorf("ingest_time is required")
	}
	if len(batch.GetPoints()) == 0 {
		return fmt.Errorf("at least one point is required")
	}
	for i, point := range batch.GetPoints() {
		if err := ValidatePoint(point); err != nil {
			return fmt.Errorf("point[%d]: %w", i, err)
		}
	}
	return nil
}

func ValidatePoint(point *telemetryv1.CanonicalPoint) error {
	if point == nil {
		return fmt.Errorf("point is required")
	}
	if point.GetMessageId() == "" {
		return fmt.Errorf("message_id is required")
	}
	if point.GetChannelKey() == "" {
		return fmt.Errorf("channel_key is required")
	}
	if point.GetEventTime() == nil {
		return fmt.Errorf("event_time is required")
	}
	if point.GetDataType() == telemetryv1.DataType_DATA_TYPE_UNSPECIFIED {
		return fmt.Errorf("data_type is required")
	}
	if point.GetValue() == nil {
		return fmt.Errorf("value is required")
	}
	return nil
}

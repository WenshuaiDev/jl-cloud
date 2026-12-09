package httpkit

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	kratoserrors "github.com/go-kratos/kratos/v3/errors"
	"google.golang.org/protobuf/types/known/typepb"
	"google.golang.org/protobuf/types/known/wrapperspb"
)

func TestCanonicalCodecUsesProtoJSONNamesAndEnums(t *testing.T) {
	codec := canonicalJSONCodec{}
	input := []byte(`{"typeUrl":"type.googleapis.com/example.Type","kind":"TYPE_INT64"}`)
	var field typepb.Field
	if err := codec.Unmarshal(input, &field); err != nil {
		t.Fatalf("unmarshal camelCase protojson: %v", err)
	}
	if field.GetTypeUrl() != "type.googleapis.com/example.Type" || field.GetKind() != typepb.Field_TYPE_INT64 {
		t.Fatalf("unexpected decoded field: %+v", &field)
	}
	out, err := codec.Marshal(&field)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	payload := string(out)
	if !strings.Contains(payload, `"typeUrl"`) || strings.Contains(payload, `"type_name"`) {
		t.Fatalf("not canonical camelCase JSON: %s", payload)
	}
	if !strings.Contains(payload, `"kind":"TYPE_INT64"`) {
		t.Fatalf("enum is not canonical name string: %s", payload)
	}
	if strings.Contains(payload, `"oneofIndex"`) || strings.Contains(payload, `"cardinality"`) {
		t.Fatalf("zero-value fields must be omitted: %s", payload)
	}
}

func TestCanonicalCodecScalarWireForms(t *testing.T) {
	codec := canonicalJSONCodec{}
	integer := wrapperspb.Int64(9223372036854775000)
	out, err := codec.Marshal(integer)
	if err != nil {
		t.Fatalf("marshal int64 wrapper: %v", err)
	}
	if string(out) != `"9223372036854775000"` {
		t.Fatalf("int64 is not stringified: %s", out)
	}

	blob := wrapperspb.Bytes([]byte{0xde, 0xad, 0xbe, 0xef})
	out, err = codec.Marshal(blob)
	if err != nil {
		t.Fatalf("marshal bytes: %v", err)
	}
	if string(out) != `"3q2+7w=="` {
		t.Fatalf("bytes are not base64: %s", out)
	}
}

func TestErrorEncoderPlatformContract(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/openapi/v1/devices/missing", nil)
	req.Header.Set("x-trace-id", "trc-test-001")
	recorder := httptest.NewRecorder()
	err := kratoserrors.New(404, "DEVICE_NOT_FOUND", "device missing not found").WithMetadata(map[string]string{"deviceId": "missing"})

	ErrorEncoder(recorder, req, err)

	resp := recorder.Result()
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("status=%d", resp.StatusCode)
	}
	var body map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		t.Fatalf("invalid error JSON: %v", err)
	}
	if body["code"] != "DEVICE_NOT_FOUND" || body["message"] != "device missing not found" || body["traceId"] != "trc-test-001" {
		t.Fatalf("unexpected error body: %v", body)
	}
	details, ok := body["details"].(map[string]any)
	if !ok || details["deviceId"] != "missing" {
		t.Fatalf("details missing or invalid: %v", body)
	}
	if _, exists := body["reason"]; exists {
		t.Fatalf("kratos reason leaked into platform body: %v", body)
	}
	if _, exists := body["metadata"]; exists {
		t.Fatalf("kratos metadata leaked into platform body: %v", body)
	}
	if _, isString := body["code"].(string); !isString {
		t.Fatalf("platform code must be a business string: %v", body)
	}
}

func TestErrorEncoderGeneratesTraceID(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/failure", nil)
	recorder := httptest.NewRecorder()

	ErrorEncoder(recorder, req, kratoserrors.New(503, "UNAVAILABLE_STORE", "store unavailable"))

	var body ErrorBody
	if err := json.Unmarshal(recorder.Body.Bytes(), &body); err != nil {
		t.Fatalf("invalid error JSON: %v", err)
	}
	if !strings.HasPrefix(body.TraceID, "trc_") || len(body.TraceID) != 36 {
		t.Fatalf("generated traceId invalid: %q", body.TraceID)
	}
}

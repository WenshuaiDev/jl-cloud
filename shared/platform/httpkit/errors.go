package httpkit

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"net/http"

	"github.com/go-kratos/kratos/v3/errors"
)

// ErrorBody 是平台统一错误契约（对外 API 与内部服务一致）：
//
//	{"code":"DEVICE_NOT_FOUND","message":"...","details":{...},"traceId":"..."}
type ErrorBody struct {
	Code    string            `json:"code"`
	Message string            `json:"message,omitempty"`
	Details map[string]string `json:"details,omitempty"`
	TraceID string            `json:"traceId,omitempty"`
}

// ErrorEncoder 是 Kratos ErrorEncoder 的平台实现。
// 用法：kratoshttp.NewServer(kratoshttp.ErrorEncoder(httpkit.ErrorEncoder), ...)
// Kratos HTTP status 只决定响应状态行；body code 使用业务错误码（Kratos reason），
// metadata 映射为平台 details。
func ErrorEncoder(w http.ResponseWriter, r *http.Request, err error) {
	se := errors.FromError(err)
	statusCode := se.Code
	if statusCode == 0 {
		statusCode = 500
	}
	body := ErrorBody{
		Code:    businessCode(se),
		Message: se.Message,
		Details: se.Metadata,
		TraceID: traceIDFrom(r),
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(int(statusCode))
	out, merr := json.Marshal(body)
	if merr != nil {
		out = []byte(`{"code":"INTERNAL_ERROR","message":"error encoding failure"}`)
	}
	_, _ = w.Write(out)
}

func businessCode(err *errors.Error) string {
	if err.Reason != "" {
		return err.Reason
	}
	return "INTERNAL_ERROR"
}

func traceIDFrom(r *http.Request) string {
	if v := r.Header.Get("x-trace-id"); v != "" {
		return v
	}
	if v := r.Header.Get("x-request-id"); v != "" {
		return v
	}
	var entropy [16]byte
	if _, err := rand.Read(entropy[:]); err != nil {
		return "trc_unavailable"
	}
	return "trc_" + hex.EncodeToString(entropy[:])
}

package httpkit

import (
	"encoding/json"
	"net/http"

	"github.com/go-kratos/kratos/v3/errors"
)

// ErrorBody 是平台统一错误契约（对外 API 与内部服务一致）：
//
//	{"code":404,"reason":"DEVICE_NOT_FOUND","message":"...","traceId":"...","metadata":{...}}
type ErrorBody struct {
	Code     int32             `json:"code"`
	Reason   string            `json:"reason,omitempty"`
	Message  string            `json:"message,omitempty"`
	TraceID  string            `json:"traceId,omitempty"`
	Metadata map[string]string `json:"metadata,omitempty"`
}

// ErrorEncoder 是 Kratos ErrorEncoder 的平台实现。
// 用法：kratoshttp.NewServer(kratoshttp.ErrorEncoder(httpkit.ErrorEncoder), ...)
// 经 poc/kratos 验证：kratos errors.Error 的 code/reason/message/metadata 全部正确输出，
// traceId 从请求头 x-trace-id / x-request-id 提取注入。
func ErrorEncoder(w http.ResponseWriter, r *http.Request, err error) {
	se := errors.FromError(err)
	code := se.Code
	if code == 0 {
		code = 500
	}
	body := ErrorBody{
		Code:     code,
		Reason:   se.Reason,
		Message:  se.Message,
		TraceID:  traceIDFrom(r),
		Metadata: se.Metadata,
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(int(code))
	out, merr := json.Marshal(body)
	if merr != nil {
		// 兜底：错误响应本身序列化失败时输出最小合法结构
		out = []byte(`{"code":500,"reason":"INTERNAL","message":"error encoding failure"}`)
	}
	_, _ = w.Write(out)
}

func traceIDFrom(r *http.Request) string {
	if v := r.Header.Get("x-trace-id"); v != "" {
		return v
	}
	return r.Header.Get("x-request-id")
}

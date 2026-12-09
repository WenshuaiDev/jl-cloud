// Kratos v3 + proto-first 契约链 POC 服务端。
// 验证项：统一错误模型、middleware 链、canonical JSON、SSE 流式。
package main

import (
	"context"
	"log/slog"
	"net/http"
	"os"
	"time"

	"github.com/go-kratos/kratos/v3"
	"github.com/go-kratos/kratos/v3/errors"
	"github.com/go-kratos/kratos/v3/middleware"
	"github.com/go-kratos/kratos/v3/middleware/recovery"
	kratoshttp "github.com/go-kratos/kratos/v3/transport/http"
	"github.com/go-kratos/kratos/v3/transport"

	v1 "poc-kratos/api/iot/v1"
)

func main() {
	logger := slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelWarn}))

	httpSrv := kratoshttp.NewServer(
		kratoshttp.Address(":8000"),
		kratoshttp.ErrorEncoder(PlatformErrorEncoder),
		kratoshttp.Middleware(
			recovery.Recovery(),
			AuditMiddleware(logger),
			AuthMiddleware(),
			TenantMiddleware(),
			ValidateMiddleware(),
		),
	)

	v1.RegisterDeviceServiceHTTPServer(httpSrv, NewDeviceService())
	v1.RegisterTelemetryServiceHTTPServer(httpSrv, NewTelemetryService())
	v1.RegisterCommandServiceHTTPServer(httpSrv, NewCommandService())
	v1.RegisterSubscriptionServiceHTTPServer(httpSrv, NewSubscriptionService())

	app := kratos.New(
		kratos.Name("poc-kratos"),
		kratos.Server(httpSrv),
	)
	if err := app.Run(); err != nil {
		panic(err)
	}
}

// PlatformErrorEncoder 输出平台统一错误结构：
// {"code":404,"reason":"DEVICE_NOT_FOUND","message":"...","traceId":"...","metadata":{...}}
// 验证选型文档要求：custom error encoder 适配统一错误契约。
func PlatformErrorEncoder(w http.ResponseWriter, r *http.Request, err error) {
	se := errors.FromError(err)
	code := se.Code
	if code == 0 {
		code = 500
	}
	traceID := r.Header.Get("x-trace-id")
	if traceID == "" {
		traceID = r.Header.Get("x-request-id")
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(int(code))
	body := map[string]any{
		"code":     code,
		"reason":   se.Reason,
		"message":  se.Message,
		"traceId":  traceID,
		"metadata": se.Metadata,
	}
	writeJSON(w, body)
}

func writeJSON(w http.ResponseWriter, v map[string]any) {
	out := []byte("{")
	first := true
	for k, val := range v {
		if val == nil || val == "" {
			continue
		}
		if !first {
			out = append(out, ',')
		}
		first = false
		b, _ := jsonMarshal(k)
		out = append(out, b...)
		out = append(out, ':')
		b2, _ := jsonMarshal(val)
		out = append(out, b2...)
	}
	out = append(out, '}')
	_, _ = w.Write(out)
}

func jsonMarshal(v any) ([]byte, error) {
	switch x := v.(type) {
	case string:
		return []byte(`"` + x + `"`), nil
	case int32:
		return []byte(itoa(int(x))), nil
	case map[string]string:
		if len(x) == 0 {
			return []byte("null"), nil
		}
	}
	return []byte(`"` + strings_v(v) + `"`), nil
}

func itoa(i int) string {
	if i == 0 {
		return "0"
	}
	neg := i < 0
	if neg {
		i = -i
	}
	var b [12]byte
	pos := len(b)
	for i > 0 {
		pos--
		b[pos] = byte('0' + i%10)
		i /= 10
	}
	if neg {
		pos--
		b[pos] = '-'
	}
	return string(b[pos:])
}

func strings_v(v any) string {
	if s, ok := v.(string); ok {
		return s
	}
	return ""
}

// AuditMiddleware 审计骨架：记录方法与路径。
func AuditMiddleware(logger *slog.Logger) middleware.Middleware {
	return func(handler middleware.Handler) middleware.Handler {
		return func(ctx context.Context, req any) (any, error) {
			start := time.Now()
			reply, err := handler(ctx, req)
			_ = start
			return reply, err
		}
	}
}

// AuthMiddleware 认证桩：要求 x-api-key 头存在（验证 middleware 链路与 401 错误模型）。
func AuthMiddleware() middleware.Middleware {
	return func(handler middleware.Handler) middleware.Handler {
		return func(ctx context.Context, req any) (any, error) {
			if tr, ok := transport.FromServerContext(ctx); ok {
				key := tr.RequestHeader().Get("x-api-key")
				if key == "" {
					return nil, v1.ErrorUnauthenticated("missing x-api-key header")
				}
			}
			return handler(ctx, req)
		}
	}
}

// tenantKey 是租户上下文的键。
type tenantKey struct{}

// TenantMiddleware 从 header 提取租户（模拟服务端推导），放入 context。
func TenantMiddleware() middleware.Middleware {
	return func(handler middleware.Handler) middleware.Handler {
		return func(ctx context.Context, req any) (any, error) {
			if tr, ok := transport.FromServerContext(ctx); ok {
				tid := tr.RequestHeader().Get("x-tenant-id")
				if tid != "" {
					ctx = context.WithValue(ctx, tenantKey{}, tid)
				}
			}
			return handler(ctx, req)
		}
	}
}

// TenantFromContext 读取租户。
func TenantFromContext(ctx context.Context) string {
	if v, ok := ctx.Value(tenantKey{}).(string); ok {
		return v
	}
	return ""
}

// ValidateMiddleware 基于 protovalidate 的请求校验。
// 验证选型文档要求：protovalidate 在 middleware 链中工作。
func ValidateMiddleware() middleware.Middleware {
	return func(handler middleware.Handler) middleware.Handler {
		return func(ctx context.Context, req any) (any, error) {
			if err := protovalidateValidate(req); err != nil {
				return nil, v1.ErrorInvalidArgument("%s", err.Error())
			}
			return handler(ctx, req)
		}
	}
}

// Kratos v3 + proto-first 契约链 POC 服务端。
// 验证项：统一错误模型、middleware 链、canonical JSON、SSE 流式。
package main

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"log/slog"
	"net/http"
	"os"
	"time"

	"github.com/go-kratos/kratos/v3"
	"github.com/go-kratos/kratos/v3/errors"
	"github.com/go-kratos/kratos/v3/middleware"
	"github.com/go-kratos/kratos/v3/middleware/recovery"
	"github.com/go-kratos/kratos/v3/transport"
	kratoshttp "github.com/go-kratos/kratos/v3/transport/http"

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
// {"code":"DEVICE_NOT_FOUND","message":"...","details":{...},"traceId":"..."}
// Kratos HTTP status 只决定响应状态行；body code 使用业务错误码。
func PlatformErrorEncoder(w http.ResponseWriter, r *http.Request, err error) {
	se := errors.FromError(err)
	statusCode := se.Code
	if statusCode == 0 {
		statusCode = 500
	}
	traceID := r.Header.Get("x-trace-id")
	if traceID == "" {
		traceID = r.Header.Get("x-request-id")
	}
	if traceID == "" {
		traceID = newTraceID()
	}
	body := map[string]any{
		"code":    businessCode(se),
		"message": se.Message,
		"traceId": traceID,
	}
	if len(se.Metadata) > 0 {
		body["details"] = se.Metadata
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

func newTraceID() string {
	var entropy [16]byte
	if _, err := rand.Read(entropy[:]); err != nil {
		return "trc_unavailable"
	}
	return "trc_" + hex.EncodeToString(entropy[:])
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

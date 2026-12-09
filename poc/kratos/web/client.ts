import createClient from "openapi-fetch";
import type { paths } from "./schema";

const baseUrl = "http://127.0.0.1:8000";
const client = createClient<paths>({
  baseUrl,
  headers: { "x-api-key": "test", "x-trace-id": "trc-ts-smoke" },
});

const created = await client.POST("/openapi/v1/devices", {
  body: { productId: "p1", displayName: "TS smoke 桥墩采集站" },
});
if (!created.response.ok) {
  throw new Error(`create device failed: HTTP ${created.response.status}`);
}
const device = created.data?.device;
if (!device) {
  throw new Error("create device response missing device");
}
if (typeof device.status !== "string" || !device.status.startsWith("DEVICE_STATUS_")) {
  throw new Error(`status is not a string enum: ${JSON.stringify(device.status)}`);
}
if (typeof device.channelCount !== "string") {
  throw new Error(`channelCount is not canonical int64 string: ${JSON.stringify(device.channelCount)}`);
}

const missing = await client.GET("/openapi/v1/devices/{deviceId}", {
  params: { path: { deviceId: "nonexistent" } },
});
if (missing.response.status !== 404) {
  throw new Error(`missing device status=${missing.response.status}, want 404`);
}
const errorBody = ((missing as { error?: unknown }).error ?? {}) as {
  code?: unknown;
  message?: unknown;
  traceId?: unknown;
  reason?: unknown;
  metadata?: unknown;
};
if (errorBody.code !== "DEVICE_NOT_FOUND" || typeof errorBody.message !== "string" || errorBody.traceId !== "trc-ts-smoke") {
  throw new Error(`platform error contract mismatch: ${JSON.stringify(errorBody)}`);
}
if ("reason" in errorBody || "metadata" in errorBody) {
  throw new Error(`kratos error shape leaked: ${JSON.stringify(errorBody)}`);
}

console.log(JSON.stringify({ ok: true, deviceId: device.deviceId, status: device.status, channelCount: device.channelCount }));

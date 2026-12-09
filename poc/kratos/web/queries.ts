import { queryOptions } from "@tanstack/react-query";
import createClient from "openapi-fetch";
import type { paths } from "./schema";

const client = createClient<paths>({ baseUrl: "http://127.0.0.1:8000" });

export function deviceQueryOptions(deviceId: string) {
  return queryOptions({
    queryKey: ["iot", "device", deviceId] as const,
    queryFn: async () => {
      const { data, error } = await client.GET("/openapi/v1/devices/{deviceId}", {
        params: { path: { deviceId } },
      });
      if (error) {
        throw new Error(`device query failed: ${JSON.stringify(error)}`);
      }
      return data;
    },
  });
}

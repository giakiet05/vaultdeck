import { describe, expect, it } from "vitest";
import { ApiError, apiGet, getHealth } from "./api";

/** Builds a fetch stub that returns the given status and body. */
function stubFetch(status: number, body: string): typeof fetch {
  return async () => new Response(body, { status, headers: { "Content-Type": "application/json" } });
}

describe("apiGet", () => {
  it("returns the decoded body on 2xx", async () => {
    await expect(apiGet("/api/x", [], stubFetch(200, '{"a":1}'))).resolves.toEqual({ a: 1 });
  });

  it("throws ApiError with server code on error responses", async () => {
    const err = await apiGet("/api/x", [], stubFetch(404, '{"error":{"code":"deck_not_found","message":"nope"}}')).catch(
      (e: unknown) => e,
    );
    expect(err).toBeInstanceOf(ApiError);
    expect(err).toMatchObject({ status: 404, code: "deck_not_found", message: "nope" });
  });

  it("maps network failures to network_error", async () => {
    const failing: typeof fetch = async () => {
      throw new TypeError("Failed to fetch");
    };
    await expect(apiGet("/api/x", [], failing)).rejects.toMatchObject({ code: "network_error" });
  });

  it("rejects invalid JSON", async () => {
    await expect(apiGet("/api/x", [], stubFetch(200, "<html>"))).rejects.toMatchObject({ code: "bad_response" });
  });
});

describe("getHealth", () => {
  it("accepts a degraded 503 body", async () => {
    await expect(getHealth(stubFetch(503, '{"status":"degraded","database":"unreachable"}'))).resolves.toEqual({
      status: "degraded",
      database: "unreachable",
    });
  });
});

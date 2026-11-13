/** Shape of every error response returned by the ofs API. */
export interface ApiErrorBody {
  error: { code: string; message: string; request_id?: string };
}

/** Error thrown by apiGet for non-2xx responses. */
export class ApiError extends Error {
  /**
   * @param status HTTP status code.
   * @param code stable machine-readable code from the server, or "network_error"/"bad_response".
   * @param message human-readable message.
   */
  constructor(
    public readonly status: number,
    public readonly code: string,
    message: string,
  ) {
    super(message);
    this.name = "ApiError";
  }
}

/** Response of GET /api/health. */
export interface Health {
  status: "ok" | "degraded";
  database: "ok" | "unreachable";
}

/**
 * Performs a GET against the ofs API and decodes JSON.
 * A non-2xx response is returned as data (not thrown) only when its status is in
 * `acceptStatuses`, e.g. the 503 "degraded" health body.
 *
 * @param path API path starting with /api/.
 * @param acceptStatuses extra non-2xx statuses whose JSON body is a valid result.
 * @param fetchImpl injectable fetch for tests.
 * @returns the decoded body.
 * @throws ApiError on network failures, unexpected statuses or invalid JSON.
 */
export async function apiGet<T>(
  path: string,
  acceptStatuses: number[] = [],
  fetchImpl: typeof fetch = fetch,
): Promise<T> {
  let res: Response;
  try {
    res = await fetchImpl(path, { headers: { Accept: "application/json" } });
  } catch (err) {
    throw new ApiError(0, "network_error", `cannot reach server: ${String(err)}`);
  }

  let body: unknown;
  try {
    body = await res.json();
  } catch (err) {
    throw new ApiError(res.status, "bad_response", `invalid JSON from ${path}: ${String(err)}`);
  }

  if (res.ok || acceptStatuses.includes(res.status)) {
    return body as T;
  }
  const e = (body as Partial<ApiErrorBody>).error;
  throw new ApiError(res.status, e?.code ?? "http_error", e?.message ?? `HTTP ${res.status}`);
}

/**
 * Fetches server health. A 503 still carries a valid Health body ("degraded").
 *
 * @param fetchImpl injectable fetch for tests.
 */
export function getHealth(fetchImpl: typeof fetch = fetch): Promise<Health> {
  return apiGet<Health>("/api/health", [503], fetchImpl);
}

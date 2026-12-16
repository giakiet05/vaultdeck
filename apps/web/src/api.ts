/** Session-bound CSRF credential, held only in memory. */
let csrfToken = "";

/** Replaces the current browser anti-CSRF token after login or logout. */
export function setCSRFToken(value: string): void { csrfToken = value; }

/** Runtime config injected by the web container entrypoint. */
interface RuntimeConfig {
  API_URL?: string;
  APP_VERSION?: string;
}

/**
 * Resolves the release tag injected into window.__CONFIG__.APP_VERSION at container start.
 *
 * @returns non-empty version string, defaulting to "dev".
 */
export function appVersion(): string {
  const win = typeof window !== "undefined" ? (window as unknown as { __CONFIG__?: RuntimeConfig }) : undefined;
  return win?.__CONFIG__?.APP_VERSION?.trim() || "dev";
}

/**
 * Resolves the configured API base URL (empty string for same-origin requests).
 * Prefers runtime window.__CONFIG__.API_URL, falling back to Vite's VITE_API_URL.
 *
 * @returns base URL without a trailing slash, or "" for same-origin.
 */
export function apiBaseUrl(): string {
  const win = typeof window !== "undefined" ? (window as unknown as { __CONFIG__?: RuntimeConfig }) : undefined;
  const raw = win?.__CONFIG__?.API_URL ?? (import.meta.env.VITE_API_URL as string | undefined) ?? "";
  return raw.trim().replace(/\/+$/, "");
}

/**
 * Builds a full API URL for a path starting with /api/.
 *
 * @param path API path starting with /api/.
 * @returns resolved URL string.
 */
export function apiUrl(path: string): string {
  const base = apiBaseUrl();
  return base ? `${base}${path}` : path;
}

import type { Card, CardInput, Deck, DeckNote, DeckOverrides, Grade, Job, MockSummary, NextCard, Rating, ReviewMode, Settings, Source, Stats, Token, VaultNote, VaultSummary } from "./types";

/** Shape of every error response returned by the VaultDeck API. */
export interface ApiErrorBody {
  error: { code: string; message: string; request_id?: string };
}

/** Error thrown by API calls for non-2xx responses. */
export class ApiError extends Error {
  /**
   * @param status HTTP status code (0 for network failures).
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
  version?: string;
}

/**
 * Performs a request against the VaultDeck API and decodes JSON.
 * A non-2xx response is returned as data (not thrown) only when its status is in
 * `acceptStatuses`, e.g. the 503 "degraded" health body.
 *
 * @param path API path starting with /api/.
 * @param init method and optional JSON body.
 * @param acceptStatuses extra non-2xx statuses whose JSON body is a valid result.
 * @param fetchImpl injectable fetch for tests.
 * @returns the decoded body (undefined for empty 204 responses).
 * @throws ApiError on network failures, unexpected statuses or invalid JSON.
 */
export async function apiRequest<T>(
  path: string,
  init: { method?: string; body?: unknown } = {},
  acceptStatuses: number[] = [],
  fetchImpl: typeof fetch = fetch,
): Promise<T> {
  let res: Response;
  try {
    res = await fetchImpl(apiUrl(path), {
      method: init.method ?? "GET",
      credentials: "include",
      headers: { Accept: "application/json", ...(csrfToken && init.method && !["GET", "HEAD", "OPTIONS"].includes(init.method) ? { "X-CSRF-Token": csrfToken } : {}), ...(init.body !== undefined ? { "Content-Type": "application/json" } : {}) },
      body: init.body !== undefined ? JSON.stringify(init.body) : undefined,
    });
  } catch (err) {
    throw new ApiError(0, "network_error", `cannot reach server: ${String(err)}`);
  }

  const text = await res.text();
  let body: unknown = undefined;
  if (text !== "") {
    try {
      body = JSON.parse(text);
    } catch (err) {
      throw new ApiError(res.status, "bad_response", `invalid JSON from ${path}: ${String(err)}`);
    }
  }

  if (res.ok || acceptStatuses.includes(res.status)) {
    return body as T;
  }
  if (res.status === 401 && !path.startsWith("/api/auth/") && typeof window !== "undefined") window.dispatchEvent(new Event("vaultdeck:unauthorized"));
  const e = (body as Partial<ApiErrorBody> | undefined)?.error;
  throw new ApiError(res.status, e?.code ?? "http_error", e?.message ?? `HTTP ${res.status}`);
}

/**
 * GET helper kept for backwards compatibility with the first milestone.
 *
 * @param path API path.
 * @param acceptStatuses extra statuses accepted as data.
 * @param fetchImpl injectable fetch.
 */
export function apiGet<T>(path: string, acceptStatuses: number[] = [], fetchImpl: typeof fetch = fetch): Promise<T> {
  return apiRequest<T>(path, {}, acceptStatuses, fetchImpl);
}

/**
 * Fetches server health. A 503 still carries a valid Health body ("degraded").
 *
 * @param fetchImpl injectable fetch for tests.
 */
export function getHealth(fetchImpl: typeof fetch = fetch): Promise<Health> {
  return apiGet<Health>("/api/health", [503], fetchImpl);
}

/** Builds a query string, skipping empty values. */
function qs(params: Record<string, string | number | undefined>): string {
  const sp = new URLSearchParams();
  for (const [k, v] of Object.entries(params)) {
    if (v !== undefined && v !== "") sp.set(k, String(v));
  }
  const s = sp.toString();
  return s ? `?${s}` : "";
}

/** Card list filter. */
export interface CardFilter {
  deck_id?: string;
  note_id?: string;
  status?: string;
  type?: string;
  q?: string;
  limit?: number;
  offset?: number;
}

/** Typed endpoints of the VaultDeck API. */
export const api = {
  decks: () => apiRequest<Deck[]>("/api/decks"),
  deck: (id: string) => apiRequest<Deck>(`/api/decks/${id}`),
  createDeck: (input: { name: string; description: string; options: DeckOverrides }) =>
    apiRequest<Deck>("/api/decks", { method: "POST", body: input }),
  updateDeck: (id: string, input: { name: string; description: string; options: DeckOverrides }) =>
    apiRequest<Deck>(`/api/decks/${id}`, { method: "PUT", body: input }),
  deleteDeck: (id: string) => apiRequest<void>(`/api/decks/${id}`, { method: "DELETE" }),

  deckSources: (id: string) => apiRequest<Source[]>(`/api/decks/${id}/sources`),
  addDeckSource: (deckId: string, input: { vault_id: string; kind: "file" | "folder"; path: string; exclude?: string[] }) =>
    apiRequest<Source>(`/api/decks/${deckId}/sources`, { method: "POST", body: input }),
  removeSource: (id: string) => apiRequest<void>(`/api/sources/${id}`, { method: "DELETE" }),
  deckNotes: (id: string) => apiRequest<DeckNote[]>(`/api/decks/${id}/notes`),
  vaults: () => apiRequest<VaultSummary[]>("/api/vaults"),
  vaultNotes: (vaultId: string) => apiRequest<VaultNote[]>(`/api/vaults/${vaultId}/notes`),
  renameVault: (vaultId: string, name: string) =>
    apiRequest<void>(`/api/vaults/${vaultId}`, { method: "PATCH", body: { name } }),

  sync: (deckId: string) => apiRequest<Job>(`/api/decks/${deckId}/sync`, { method: "POST" }),
  deckJobs: (deckId: string, limit = 10) => apiRequest<Job[]>(`/api/decks/${deckId}/jobs${qs({ limit })}`),
  jobs: (limit = 20) => apiRequest<Job[]>(`/api/jobs${qs({ limit })}`),
  job: (id: string) => apiRequest<Job>(`/api/jobs/${id}`),

  cards: (f: CardFilter) =>
    apiRequest<{ cards: Card[]; total: number }>(`/api/cards${qs({ ...f })}`),
  createCard: (deckId: string, input: CardInput) =>
    apiRequest<Card>(`/api/decks/${deckId}/cards`, { method: "POST", body: input }),
  updateCard: (id: string, input: CardInput) => apiRequest<Card>(`/api/cards/${id}`, { method: "PUT", body: input }),
  deleteCard: (id: string) => apiRequest<void>(`/api/cards/${id}`, { method: "DELETE" }),
  archiveCard: (id: string) => apiRequest<void>(`/api/cards/${id}/archive`, { method: "POST" }),
  unarchiveCard: (id: string) => apiRequest<void>(`/api/cards/${id}/unarchive`, { method: "POST" }),
  regenerateCard: (id: string) => apiRequest<void>(`/api/cards/${id}/regenerate`, { method: "POST" }),
  approveDrafts: (deckId: string, ids?: string[]) =>
    apiRequest<{ approved: number; archived: number }>(`/api/decks/${deckId}/drafts/approve`, {
      method: "POST",
      body: { ids: ids ?? [] },
    }),
  rejectDrafts: (deckId: string, ids?: string[]) =>
    apiRequest<{ rejected: number }>(`/api/decks/${deckId}/drafts/reject`, { method: "POST", body: { ids: ids ?? [] } }),

  nextCard: (deckId?: string, mode?: ReviewMode) =>
    apiRequest<NextCard>(`/api/review/next${qs({ deck_id: deckId, mode: mode === "all" ? undefined : mode })}`),
  grade: (cardId: string, answer: string) => apiRequest<Grade>(`/api/review/${cardId}/grade`, { method: "POST", body: { answer } }),
  rate: (cardId: string, rating: Rating) =>
    apiRequest<unknown>(`/api/review/${cardId}`, { method: "POST", body: { rating } }),
  stats: (deckId?: string) => apiRequest<Stats>(`/api/stats${qs({ deck_id: deckId })}`),

  settings: () => apiRequest<Settings>("/api/settings"),
  defaultSettings: () => apiRequest<Settings>("/api/settings/defaults"),
  saveSettings: (s: Settings) => apiRequest<Settings>("/api/settings", { method: "PUT", body: s }),

  tokens: () => apiRequest<Token[]>("/api/tokens"),
  createToken: (name: string) => apiRequest<Token & { token: string }>("/api/tokens", { method: "POST", body: { name } }),
  revokeToken: (id: string) => apiRequest<void>(`/api/tokens/${id}`, { method: "DELETE" }),

  /**
   * Mock data counts, or null when the server runs without APP_MODE=dev (the routes do not exist).
   *
   * @throws ApiError for any failure other than the missing route.
   */
  mockStatus: async (): Promise<MockSummary | null> => {
    try {
      return await apiRequest<MockSummary>("/api/dev/mock");
    } catch (err) {
      if (err instanceof ApiError && err.status === 404) return null;
      throw err;
    }
  },
  createMock: () => apiRequest<MockSummary>("/api/dev/mock", { method: "POST" }),
  resetMock: () => apiRequest<MockSummary>("/api/dev/mock/reset", { method: "POST" }),
  deleteMock: () => apiRequest<MockSummary>("/api/dev/mock", { method: "DELETE" }),
};

/**
 * Extracts a user-facing message from any thrown value.
 *
 * @param err the error.
 */
export function errorText(err: unknown): string {
  if (err instanceof ApiError) return err.message;
  return err instanceof Error ? err.message : String(err);
}

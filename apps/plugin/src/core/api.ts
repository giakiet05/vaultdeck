import type { SourceRule } from "./matcher";

/** Minimal HTTP abstraction so the core never imports Obsidian (and stays testable). */
export interface HttpPort {
  /**
   * Performs a request and never throws for HTTP error statuses.
   *
   * @param req method, absolute URL, headers and optional JSON body text.
   * @returns status and raw body text.
   * @throws only on network failures.
   */
  request(req: { method: string; url: string; headers: Record<string, string>; body?: string }): Promise<{
    status: number;
    text: string;
  }>;
}

/** Error raised for non-2xx responses or network failures. */
export class VaultDeckApiError extends Error {
  /**
   * @param status HTTP status, or 0 for network failures.
   * @param code server error code (e.g. "not_tracked"), "network_error" or "http_error".
   * @param message human-readable description.
   */
  constructor(
    public readonly status: number,
    public readonly code: string,
    message: string,
  ) {
    super(message);
    this.name = "VaultDeckApiError";
  }

  /** True when retrying later may succeed (network failure, 408, 429 or 5xx). */
  get retryable(): boolean {
    return this.status === 0 || this.status === 408 || this.status === 429 || this.status >= 500;
  }
}

/** Response of GET /api/ingest/sources. */
export interface RulesResponse {
  sources: SourceRule[];
  excludes: string[];
  max_note_bytes: number;
}

/** A deck as listed for the picker. */
export interface DeckSummary {
  id: string;
  name: string;
}

/** Response of POST /api/ingest/reconcile. */
export interface ReconcileResponse {
  need: string[];
  gone: string[];
  renames: { from: string; to: string }[];
}

/** Connection settings for the API client. */
export interface ApiConfig {
  serverUrl: string;
  token: string;
  vaultKey: string;
  vaultName: string;
}

/** Typed client for the VaultDeck ingest API. */
export class VaultDeckApi {
  /**
   * @param http transport.
   * @param config returns the current settings (read on every call so edits apply immediately).
   */
  constructor(
    private readonly http: HttpPort,
    private readonly config: () => ApiConfig,
  ) {}

  /** Sends a request and decodes the JSON response; throws VaultDeckApiError on failure. */
  private async call<T>(method: string, path: string, body?: unknown): Promise<T> {
    const cfg = this.config();
    const url = cfg.serverUrl.replace(/\/+$/, "") + path;
    let res: { status: number; text: string };
    try {
      res = await this.http.request({
        method,
        url,
        headers: { Authorization: `Bearer ${cfg.token}`, "Content-Type": "application/json", Accept: "application/json" },
        body: body === undefined ? undefined : JSON.stringify(body),
      });
    } catch (err) {
      throw new VaultDeckApiError(0, "network_error", `cannot reach ${cfg.serverUrl}: ${String(err)}`);
    }
    let parsed: unknown = undefined;
    if (res.text !== "") {
      try {
        parsed = JSON.parse(res.text);
      } catch {
        throw new VaultDeckApiError(res.status, "bad_response", `non-JSON response from ${path} (HTTP ${res.status})`);
      }
    }
    if (res.status < 200 || res.status >= 300) {
      const e = (parsed as { error?: { code?: string; message?: string } } | undefined)?.error;
      throw new VaultDeckApiError(res.status, e?.code ?? "http_error", e?.message ?? `HTTP ${res.status} from ${path}`);
    }
    return parsed as T;
  }

  /** Vault identification sent with every write. */
  private vault() {
    const cfg = this.config();
    return { vault: cfg.vaultKey, vault_name: cfg.vaultName };
  }

  /** Fetches the tracking rules of this vault. */
  rules(): Promise<RulesResponse> {
    const v = this.vault();
    return this.call("GET", `/api/ingest/sources?vault=${encodeURIComponent(v.vault)}&vault_name=${encodeURIComponent(v.vault_name)}`);
  }

  /** Lists decks for the picker. */
  decks(): Promise<DeckSummary[]> {
    return this.call("GET", "/api/ingest/decks");
  }

  /**
   * Creates a deck with default options.
   *
   * @param name deck name.
   */
  createDeck(name: string): Promise<DeckSummary> {
    return this.call("POST", "/api/ingest/decks", { name });
  }

  /**
   * Adds a note or folder to a deck.
   *
   * @param deckId target deck.
   * @param path vault-relative path ("" = whole vault).
   * @param kind "file" or "folder".
   */
  addSource(deckId: string, path: string, kind: "file" | "folder"): Promise<SourceRule> {
    return this.call("POST", "/api/ingest/sources", { ...this.vault(), deck_id: deckId, path, kind, exclude: [] });
  }

  /**
   * Uploads note content.
   *
   * @param path vault-relative path.
   * @param sha256 hex hash of content.
   * @param content note text.
   */
  upsert(path: string, sha256: string, content: string): Promise<unknown> {
    return this.call("PUT", "/api/ingest/files", { ...this.vault(), path, sha256, content });
  }

  /** Reports a deleted note. */
  delete(path: string): Promise<unknown> {
    return this.call("POST", "/api/ingest/files/delete", { ...this.vault(), path });
  }

  /** Reports a renamed note. */
  rename(oldPath: string, newPath: string): Promise<unknown> {
    return this.call("POST", "/api/ingest/files/rename", { ...this.vault(), old_path: oldPath, new_path: newPath });
  }

  /**
   * Sends the hashes of every tracked note; the server applies renames/deletions.
   *
   * @param hashes path -> hex sha256.
   * @returns the paths the server needs uploaded.
   */
  reconcile(hashes: Record<string, string>): Promise<ReconcileResponse> {
    return this.call("POST", "/api/ingest/reconcile", { ...this.vault(), hashes });
  }
}

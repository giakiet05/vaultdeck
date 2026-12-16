import { VaultDeckApiError, type VaultDeckApi } from "./api";
import { sha256Hex } from "./hash";
import { isMarkdown, isTracked, type SourceRule } from "./matcher";
import { OpQueue, type Op } from "./queue";

/** Read access to the vault (implemented with Obsidian's Vault API). */
export interface VaultPort {
  /** Vault-relative paths of every Markdown file. */
  listMarkdown(): string[];
  /** Current content of a file, or null if it no longer exists. */
  read(path: string): Promise<string | null>;
}

/** Persistence of the pending queue (implemented with Plugin.saveData). */
export interface QueueStore {
  save(ops: Op[]): Promise<void>;
}

/** Timer abstraction so tests control time. */
export interface Clock {
  setTimeout(fn: () => void, ms: number): unknown;
  clearTimeout(handle: unknown): void;
}

/** Engine state shown in the status bar. */
export type Status =
  | { state: "unconfigured" }
  | { state: "synced" }
  | { state: "pending"; count: number }
  | { state: "offline"; count: number; error: string }
  | { state: "error"; error: string };

/** Logger used for diagnostics (console in Obsidian). */
export interface Logger {
  info(msg: string, ctx?: Record<string, unknown>): void;
  warn(msg: string, ctx?: Record<string, unknown>): void;
  error(msg: string, ctx?: Record<string, unknown>): void;
}

/** Tunables of the engine. */
export interface EngineOptions {
  /** Delay after the last modify event before uploading a note. */
  debounceMs: number;
  /** First retry delay after a network failure; doubles up to maxBackoffMs. */
  baseBackoffMs: number;
  maxBackoffMs: number;
}

/**
 * Keeps the server's copy of tracked notes in sync with the vault.
 * Vault events enqueue ops; flush() sends them in order with retry/backoff;
 * reconcile() repairs anything missed while Obsidian was closed.
 */
export class SyncEngine {
  private rules: SourceRule[] = [];
  private excludes: string[] = [];
  private maxNoteBytes = 1 << 20;
  private rulesLoaded = false;
  private readonly timers = new Map<string, unknown>();
  private retryTimer: unknown = null;
  private backoffMs: number;
  private flushing: Promise<void> | null = null;
  private lastError = "";
  private offline = false;
  private readonly queue: OpQueue;

  /**
   * @param api server client.
   * @param vault vault reader.
   * @param store queue persistence.
   * @param clock timers.
   * @param log diagnostics.
   * @param opts tunables.
   * @param initialOps queue restored from plugin data.
   * @param onStatus called whenever the visible status may have changed.
   * @param isConfigured reports whether server URL and token are set.
   */
  constructor(
    private readonly api: VaultDeckApi,
    private readonly vault: VaultPort,
    private readonly store: QueueStore,
    private readonly clock: Clock,
    private readonly log: Logger,
    private readonly opts: EngineOptions,
    initialOps: readonly Op[],
    private readonly onStatus: (s: Status) => void,
    private readonly isConfigured: () => boolean,
  ) {
    this.queue = new OpQueue(initialOps);
    this.backoffMs = opts.baseBackoffMs;
  }

  /** Current status. */
  status(): Status {
    if (!this.isConfigured()) return { state: "unconfigured" };
    if (this.offline) return { state: "offline", count: this.queue.size, error: this.lastError };
    if (this.lastError) return { state: "error", error: this.lastError };
    if (this.queue.size > 0) return { state: "pending", count: this.queue.size };
    return { state: "synced" };
  }

  /** Pushes the current status to the listener. */
  private emit(): void {
    this.onStatus(this.status());
  }

  /** Pending ops (for tests and diagnostics). */
  pending(): Op[] {
    return this.queue.snapshot();
  }

  /** True when a path is selected by any deck source. */
  tracks(path: string): boolean {
    return isTracked(this.rules, path, this.excludes);
  }

  /** Tracking rules of this vault, as last fetched. */
  currentRules(): readonly SourceRule[] {
    return this.rules;
  }

  /**
   * Fetches the tracking rules from the server.
   *
   * @throws VaultDeckApiError when the server is unreachable or rejects the token.
   */
  async refreshRules(): Promise<void> {
    const res = await this.api.rules();
    this.rules = res.sources;
    this.excludes = res.excludes;
    this.maxNoteBytes = res.max_note_bytes;
    this.rulesLoaded = true;
  }

  /**
   * Full catch-up: refresh rules, send hashes of all tracked notes, queue the
   * uploads the server asks for, then flush.
   *
   * @returns how many notes the server requested.
   * @throws VaultDeckApiError when the server cannot be reached.
   */
  async reconcile(): Promise<number> {
    if (!this.isConfigured()) {
      this.emit();
      return 0;
    }
    try {
      await this.refreshRules();
      const hashes: Record<string, string> = {};
      for (const path of this.vault.listMarkdown()) {
        if (!this.tracks(path)) continue;
        const content = await this.vault.read(path);
        if (content === null || byteLength(content) > this.maxNoteBytes) continue;
        hashes[path] = await sha256Hex(content);
      }
      const res = await this.api.reconcile(hashes);
      for (const path of res.need) this.queue.push({ kind: "upsert", path });
      await this.persist();
      this.offline = false;
      this.lastError = "";
      this.log.info("vaultdeck: reconciled", {
        tracked: Object.keys(hashes).length,
        need: res.need.length,
        gone: res.gone.length,
        renames: res.renames.length,
      });
      await this.flush();
      return res.need.length;
    } catch (err) {
      this.recordError(err);
      throw err;
    } finally {
      this.emit();
    }
  }

  /** Handles a created or modified file (debounced). */
  onModify(path: string): void {
    if (!this.rulesLoaded || !this.tracks(path)) return;
    const prev = this.timers.get(path);
    if (prev !== undefined) this.clock.clearTimeout(prev);
    this.timers.set(
      path,
      this.clock.setTimeout(() => {
        this.timers.delete(path);
        void this.enqueue({ kind: "upsert", path });
      }, this.opts.debounceMs),
    );
  }

  /** Handles a deleted file. */
  onDelete(path: string): void {
    if (!this.rulesLoaded || !this.tracks(path)) return;
    this.cancelTimer(path);
    void this.enqueue({ kind: "delete", path });
  }

  /** Handles a renamed or moved file. */
  onRename(path: string, oldPath: string): void {
    if (!this.rulesLoaded) return;
    const wasTracked = this.tracks(oldPath);
    const isNowTracked = this.tracks(path);
    this.cancelTimer(oldPath);
    if (wasTracked && isMarkdown(path)) {
      // Even if the new path is outside every source, a rename keeps the note's
      // identity so moving it back later restores its cards.
      void this.enqueue({ kind: "rename", path, oldPath });
    } else if (wasTracked) {
      void this.enqueue({ kind: "delete", path: oldPath });
    } else if (isNowTracked) {
      void this.enqueue({ kind: "upsert", path });
    }
  }

  /** Cancels a pending debounce timer. */
  private cancelTimer(path: string): void {
    const t = this.timers.get(path);
    if (t !== undefined) {
      this.clock.clearTimeout(t);
      this.timers.delete(path);
    }
  }

  /** Queues an op, persists the queue and starts a flush. */
  private async enqueue(op: Op): Promise<void> {
    this.queue.push(op);
    await this.persist();
    this.emit();
    await this.flush();
  }

  /** Saves the queue; failures are logged because the in-memory queue still works. */
  private async persist(): Promise<void> {
    try {
      await this.store.save(this.queue.snapshot());
    } catch (err) {
      this.log.error("vaultdeck: failed to persist queue", { error: String(err) });
    }
  }

  /**
   * Sends pending ops in order. Network/5xx failures stop the flush and schedule a
   * retry with exponential backoff; 4xx failures drop the op (it can never succeed).
   * Concurrent calls share one run.
   */
  flush(): Promise<void> {
    if (!this.flushing) {
      this.flushing = this.runFlush().finally(() => {
        this.flushing = null;
      });
    }
    return this.flushing;
  }

  /** Body of flush(). */
  private async runFlush(): Promise<void> {
    if (!this.isConfigured()) {
      this.emit();
      return;
    }
    while (this.queue.size > 0) {
      const op = this.queue.peek()!;
      try {
        await this.send(op);
      } catch (err) {
        if (err instanceof VaultDeckApiError && (err.status === 401 || err.status === 403 || err.code === "vault_not_found")) {
          // Credentials can be replaced: preserve uploads until the account connection is repaired.
          this.recordError(err);
          await this.persist();
          this.emit();
          return;
        }
        if (err instanceof VaultDeckApiError && !err.retryable) {
          this.log.warn("vaultdeck: dropping operation rejected by server", { op, status: err.status, code: err.code });
          if (op.kind === "rename" && err.code === "note_not_found") {
            // The server never had the old path: upload the new one instead.
            this.queue.shift();
            this.queue.push({ kind: "upsert", path: op.path });
            continue;
          }
        } else {
          this.recordError(err);
          this.scheduleRetry();
          await this.persist();
          this.emit();
          return;
        }
      }
      this.queue.shift();
      this.offline = false;
      this.lastError = "";
      this.backoffMs = this.opts.baseBackoffMs;
      await this.persist();
      this.emit();
    }
  }

  /** Executes one op against the server. */
  private async send(op: Op): Promise<void> {
    switch (op.kind) {
      case "upsert": {
        const content = await this.vault.read(op.path);
        if (content === null) return; // deleted since; a delete op follows if it was tracked
        if (byteLength(content) > this.maxNoteBytes) {
          this.log.warn("vaultdeck: note too large, skipped", { path: op.path, bytes: byteLength(content) });
          return;
        }
        await this.api.upsert(op.path, await sha256Hex(content), content);
        return;
      }
      case "delete":
        try {
          await this.api.delete(op.path);
        } catch (err) {
          // Deleting something the server never stored is fine.
          if (!(err instanceof VaultDeckApiError && err.code === "note_not_found")) throw err;
        }
        return;
      case "rename":
        await this.api.rename(op.oldPath, op.path);
        return;
    }
  }

  /** Records a failure for the status bar. */
  private recordError(err: unknown): void {
    if (err instanceof VaultDeckApiError && err.retryable) {
      this.offline = true;
      this.lastError = err.message;
    } else {
      this.offline = false;
      this.lastError = err instanceof Error ? err.message : String(err);
    }
    this.log.warn("vaultdeck: sync failed", { error: this.lastError });
  }

  /** Schedules the next flush attempt with exponential backoff. */
  private scheduleRetry(): void {
    if (this.retryTimer !== null) return;
    const delay = this.backoffMs;
    this.backoffMs = Math.min(this.backoffMs * 2, this.opts.maxBackoffMs);
    this.retryTimer = this.clock.setTimeout(() => {
      this.retryTimer = null;
      void this.flush();
    }, delay);
  }

  /** Stops all timers (plugin unload). */
  dispose(): void {
    for (const t of this.timers.values()) this.clock.clearTimeout(t);
    this.timers.clear();
    if (this.retryTimer !== null) this.clock.clearTimeout(this.retryTimer);
    this.retryTimer = null;
  }
}

/** UTF-8 byte length of a string (the server limit is in bytes). */
export function byteLength(s: string): number {
  return new TextEncoder().encode(s).length;
}

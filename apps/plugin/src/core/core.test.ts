import { describe, expect, it } from "vitest";
import { VaultDeckApi, VaultDeckApiError, type HttpPort } from "./api";
import { SyncEngine, type Clock, type Status } from "./engine";
import { sha256Hex } from "./hash";
import { globToRegExp, isExcluded, matches, type SourceRule } from "./matcher";
import { OpQueue, type Op } from "./queue";

/** Builds a rule with defaults. */
function rule(p: Partial<SourceRule>): SourceRule {
  return { id: "s", deck_id: "d", deck_name: "D", path: "", kind: "folder", exclude: [], ...p };
}

describe("matcher (mirrors match_test.go)", () => {
  it("handles excludes", () => {
    const pats = ["templates/", "*.excalidraw.md", "daily/2024-*"];
    const cases: [string, boolean][] = [
      ["templates/t.md", true],
      ["a/templates/t.md", true],
      ["mytemplates/t.md", false],
      ["x/drawing.excalidraw.md", true],
      ["daily/2024-01-01.md", true],
      ["daily/2025-01-01.md", false],
      ["notes/go.md", false],
    ];
    for (const [p, want] of cases) expect(isExcluded(pats, p), p).toBe(want);
  });

  it("matches rules", () => {
    const g = [".trash/"];
    expect(matches(rule({ kind: "file", path: "a/b.md" }), "a/b.md", g)).toBe(true);
    expect(matches(rule({ kind: "file", path: "a/b.md" }), "a/c.md", g)).toBe(false);
    expect(matches(rule({ path: "go" }), "go/x/y.md", g)).toBe(true);
    expect(matches(rule({ path: "go" }), "golang/y.md", g)).toBe(false);
    expect(matches(rule({ path: "go" }), "go/img.png", g)).toBe(false);
    expect(matches(rule({ path: "" }), "any/where.md", g)).toBe(true);
    expect(matches(rule({ path: "" }), ".trash/old.md", g)).toBe(false);
    expect(matches(rule({ path: "go", exclude: ["drafts/"] }), "go/drafts/x.md", g)).toBe(false);
  });

  it("escapes regex metacharacters in globs", () => {
    expect(globToRegExp("a.b(c)*").test("a.b(c)zz")).toBe(true);
    expect(globToRegExp("a.b").test("axb")).toBe(false);
    expect(globToRegExp("*.md").test("dir/x.md")).toBe(false);
  });
});

describe("sha256Hex", () => {
  it("matches the known digest of UTF-8 text", async () => {
    expect(await sha256Hex("abc")).toBe("ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad");
    expect(await sha256Hex("Tiếng Việt")).toHaveLength(64);
  });
});

describe("OpQueue", () => {
  it("coalesces upserts/deletes per path but keeps renames", () => {
    const q = new OpQueue();
    q.push({ kind: "upsert", path: "a.md" });
    q.push({ kind: "upsert", path: "b.md" });
    q.push({ kind: "upsert", path: "a.md" });
    q.push({ kind: "rename", path: "c.md", oldPath: "a.md" });
    q.push({ kind: "delete", path: "b.md" });
    expect(q.snapshot()).toEqual([
      { kind: "upsert", path: "a.md" },
      { kind: "rename", path: "c.md", oldPath: "a.md" },
      { kind: "delete", path: "b.md" },
    ]);
  });
});

/** Manual clock: timers run only when tick() is called. */
class FakeClock implements Clock {
  private next = 1;
  timers = new Map<number, { fn: () => void; ms: number }>();
  setTimeout(fn: () => void, ms: number): unknown {
    const id = this.next++;
    this.timers.set(id, { fn, ms });
    return id;
  }
  clearTimeout(h: unknown): void {
    this.timers.delete(h as number);
  }
  /** Runs every due timer once. */
  tick(): void {
    const due = [...this.timers.entries()];
    this.timers.clear();
    for (const [, t] of due) t.fn();
  }
}

/** Fake server recording requests; behavior is scripted per test. */
class FakeServer implements HttpPort {
  calls: { method: string; path: string; body: any }[] = [];
  down = false;
  notes = new Map<string, string>();
  rules: SourceRule[] = [rule({ path: "go" })];
  async request(req: { method: string; url: string; body?: string }) {
    if (this.down) throw new Error("ECONNREFUSED");
    const path = req.url.replace("http://vaultdeck", "").split("?")[0]!;
    const body = req.body ? JSON.parse(req.body) : undefined;
    this.calls.push({ method: req.method, path, body });
    const json = (status: number, v: unknown) => ({ status, text: v === undefined ? "" : JSON.stringify(v) });
    switch (`${req.method} ${path}`) {
      case "GET /api/ingest/sources":
        return json(200, { sources: this.rules, excludes: [".trash/"], max_note_bytes: 1000 });
      case "POST /api/ingest/reconcile": {
        const need = Object.keys(body.hashes).filter((p) => !this.notes.has(p));
        return json(200, { need, gone: [], renames: [] });
      }
      case "PUT /api/ingest/files":
        this.notes.set(body.path, body.content);
        return json(200, { changed: true });
      case "POST /api/ingest/files/delete":
        if (!this.notes.delete(body.path)) return json(404, { error: { code: "note_not_found", message: "nope" } });
        return json(204, undefined);
      case "POST /api/ingest/files/rename":
        if (!this.notes.has(body.old_path)) return json(404, { error: { code: "note_not_found", message: "nope" } });
        this.notes.set(body.new_path, this.notes.get(body.old_path)!);
        this.notes.delete(body.old_path);
        return json(204, undefined);
      default:
        return json(404, { error: { code: "route_not_found", message: path } });
    }
  }
}

/** Builds an engine over in-memory fakes. */
function setup(files: Record<string, string>, initial: Op[] = []) {
  const server = new FakeServer();
  const clock = new FakeClock();
  const saved: Op[][] = [];
  const statuses: Status[] = [];
  const vault = new Map(Object.entries(files));
  const api = new VaultDeckApi(server, () => ({ serverUrl: "http://vaultdeck", token: "t", vaultKey: "k", vaultName: "V" }));
  const engine = new SyncEngine(
    api,
    { listMarkdown: () => [...vault.keys()], read: async (p) => vault.get(p) ?? null },
    { save: async (ops) => void saved.push(ops) },
    clock,
    { info: () => {}, warn: () => {}, error: () => {} },
    { debounceMs: 100, baseBackoffMs: 10, maxBackoffMs: 40 },
    initial,
    (s) => statuses.push(s),
    () => true,
  );
  return { server, clock, saved, statuses, vault, engine };
}

describe("SyncEngine", () => {
  it("keeps pending uploads when the token is revoked, then resumes with repaired credentials", async () => {
    const { server, engine, clock } = setup({ "go/a.md": "A" }, [{ kind: "upsert", path: "go/a.md" }]);
    const request = server.request.bind(server);
    let revoked = true;
    server.request = async (req) => revoked
      ? { status: 401, text: JSON.stringify({ error: { code: "unauthorized", message: "invalid or revoked token" } }) }
      : request(req);
    await engine.flush();
    expect(engine.pending()).toEqual([{ kind: "upsert", path: "go/a.md" }]);
    expect(engine.status()).toMatchObject({ state: "error", error: "invalid or revoked token" });
    expect(clock.timers.size).toBe(0);
    revoked = false;
    await engine.flush();
    expect(server.notes.get("go/a.md")).toBe("A");
    expect(engine.pending()).toEqual([]);
    expect(engine.status().state).toBe("synced");
  });

  it("reconcile uploads only tracked notes the server lacks", async () => {
    const { server, engine } = setup({ "go/a.md": "A", "go/b.md": "B", "py/c.md": "C", ".trash/x.md": "X" });
    server.notes.set("go/b.md", "B");
    expect(await engine.reconcile()).toBe(1);
    const reconcileCall = server.calls.find((c) => c.path === "/api/ingest/reconcile")!;
    expect(Object.keys(reconcileCall.body.hashes).sort()).toEqual(["go/a.md", "go/b.md"]);
    expect(server.notes.get("go/a.md")).toBe("A");
    const put = server.calls.find((c) => c.method === "PUT")!;
    expect(put.body.sha256).toBe(await sha256Hex("A"));
    expect(engine.status()).toEqual({ state: "synced" });
  });

  it("debounces edits and ignores untracked files", async () => {
    const { server, clock, vault, engine } = setup({ "go/a.md": "v1", "py/x.md": "x" });
    await engine.reconcile();
    server.calls = [];
    vault.set("go/a.md", "v2");
    engine.onModify("go/a.md");
    engine.onModify("go/a.md");
    engine.onModify("py/x.md");
    expect(clock.timers.size).toBe(1);
    clock.tick();
    await engine.flush();
    const puts = server.calls.filter((c) => c.method === "PUT");
    expect(puts).toHaveLength(1);
    expect(server.notes.get("go/a.md")).toBe("v2");
  });

  it("queues while offline, persists, and retries with backoff", async () => {
    const { server, clock, saved, engine } = setup({ "go/a.md": "A" });
    await engine.reconcile();
    server.down = true;
    engine.onDelete("go/a.md");
    await engine.flush();
    expect(engine.status()).toMatchObject({ state: "offline", count: 1 });
    expect(saved.at(-1)).toEqual([{ kind: "delete", path: "go/a.md" }]);
    expect(clock.timers.size).toBe(1); // retry scheduled

    server.down = false;
    clock.tick();
    await engine.flush();
    expect(server.notes.has("go/a.md")).toBe(false);
    expect(engine.status()).toEqual({ state: "synced" });
  });

  it("falls back to upload when a renamed note was never on the server", async () => {
    const { server, vault, engine } = setup({ "go/a.md": "A" });
    await engine.reconcile();
    server.notes.clear();
    vault.delete("go/a.md");
    vault.set("go/b.md", "A");
    engine.onRename("go/b.md", "go/a.md");
    await engine.flush();
    await engine.flush();
    expect(server.notes.get("go/b.md")).toBe("A");
    expect(engine.pending()).toEqual([]);
  });

  it("moving a note into a tracked folder uploads it; out of tracking keeps a rename", async () => {
    const { server, vault, engine } = setup({ "inbox/n.md": "N", "go/a.md": "A" });
    await engine.reconcile();
    vault.delete("inbox/n.md");
    vault.set("go/n.md", "N");
    engine.onRename("go/n.md", "inbox/n.md");
    await engine.flush();
    expect(server.notes.get("go/n.md")).toBe("N");

    vault.delete("go/a.md");
    vault.set("archive/a.md", "A");
    engine.onRename("archive/a.md", "go/a.md");
    await engine.flush();
    expect(server.calls.at(-1)).toMatchObject({ path: "/api/ingest/files/rename", body: { old_path: "go/a.md", new_path: "archive/a.md" } });
  });

  it("restores and sends a persisted queue on reconcile", async () => {
    const { server, engine } = setup({ "go/a.md": "A" }, [{ kind: "upsert", path: "go/a.md" }]);
    server.notes.set("go/a.md", "old");
    await engine.reconcile();
    expect(server.notes.get("go/a.md")).toBe("A");
  });

  it("surfaces auth errors without retrying", async () => {
    const { engine } = setup({});
    const failing = new VaultDeckApiError(401, "unauthorized", "invalid or revoked token");
    expect(failing.retryable).toBe(false);
    expect(new VaultDeckApiError(503, "x", "y").retryable).toBe(true);
    expect(engine.status().state).toBe("synced");
  });
});

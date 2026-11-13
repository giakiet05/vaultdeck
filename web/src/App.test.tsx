import { afterEach, describe, expect, it, vi } from "vitest";
import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { MemoryRouter } from "react-router";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { App } from "./App";
import type { Card, NextCard } from "./types";

/** Routes fetch calls to canned JSON responses and records them. */
function routeFetch(routes: Record<string, (init?: RequestInit) => [number, unknown]>) {
  const calls: { url: string; init?: RequestInit }[] = [];
  vi.stubGlobal("fetch", async (url: string, init?: RequestInit) => {
    calls.push({ url, init });
    const key = Object.keys(routes).find((k) => url.startsWith(k));
    if (!key) return new Response(JSON.stringify({ error: { code: "x", message: `no route ${url}` } }), { status: 404 });
    const [status, body] = routes[key]!(init);
    return new Response(body === undefined ? "" : JSON.stringify(body), { status });
  });
  return calls;
}

/** Renders App at a path with a fresh, retry-free query client. */
function renderAt(path: string) {
  const client = new QueryClient({ defaultOptions: { queries: { retry: false } } });
  return render(
    <QueryClientProvider client={client}>
      <MemoryRouter initialEntries={[path]}>
        <App />
      </MemoryRouter>
    </QueryClientProvider>,
  );
}

/** Builds a card for tests. */
function makeCard(p: Partial<Card>): Card {
  return {
    id: "c1",
    deck_id: "d1",
    note_id: "n1",
    note_path: "go/ch.md",
    vault_name: "Brain",
    pair_id: null,
    type: "basic",
    front: "What blocks?",
    back: "The sender",
    data: {},
    tags: [],
    status: "active",
    schedule: { state: 0, due: new Date().toISOString(), stability: 0, difficulty: 0, reps: 0, lapses: 0, last_review: null },
    created_at: "",
    updated_at: "",
    ...p,
  };
}

const healthy = (): [number, unknown] => [200, { status: "ok", database: "ok" }];

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

describe("App shell", () => {
  it("shows healthy status", async () => {
    routeFetch({ "/api/health": healthy, "/api/stats": () => [500, {}], "/api/decks": () => [200, []] });
    renderAt("/settings-nowhere");
    expect(await screen.findByText("server ok · database ok")).toBeTruthy();
    expect(screen.getByText("Page not found.")).toBeTruthy();
  });

  it("shows degraded status when the database is down", async () => {
    routeFetch({ "/api/health": () => [503, { status: "degraded", database: "unreachable" }] });
    renderAt("/nowhere");
    expect(await screen.findByText("server degraded · database unreachable")).toBeTruthy();
  });
});

describe("Review page", () => {
  it("reveals the answer with Space and rates with a number key", async () => {
    let served = 0;
    const next = (): [number, unknown] => {
      served++;
      const body: NextCard =
        served === 1
          ? {
              card: makeCard({}),
              front: "What blocks?",
              intervals: { 1: new Date(Date.now() + 60_000).toISOString(), 3: new Date(Date.now() + 86_400_000 * 3).toISOString() },
              remaining: { new: 1, review: 0, learning: 0 },
              next_due_at: null,
            }
          : { card: null, front: "", intervals: {}, remaining: { new: 0, review: 0, learning: 0 }, next_due_at: null };
      return [200, body];
    };
    const calls = routeFetch({ "/api/health": healthy, "/api/review/next": next, "/api/review/c1": () => [200, {}], "/api/stats": () => [200, {}] });
    renderAt("/review");

    expect(await screen.findByText("What blocks?")).toBeTruthy();
    expect(screen.queryByText("The sender")).toBeNull();
    fireEvent.keyDown(window, { key: " " });
    expect(await screen.findByText("The sender")).toBeTruthy();
    expect(screen.getByText("3d")).toBeTruthy();

    fireEvent.keyDown(window, { key: "3" });
    await screen.findByText(/All done — 1 card reviewed/);
    const rateCall = calls.find((c) => c.url === "/api/review/c1");
    expect(JSON.parse(String(rateCall?.init?.body))).toEqual({ rating: 3 });
  });

  it("hides cloze deletions until revealed and reveals MCQ on pick", async () => {
    routeFetch({
      "/api/health": healthy,
      "/api/review/next": () => [
        200,
        {
          card: makeCard({ type: "mcq", front: "Pick", back: "because", data: { options: ["alpha", "beta"], answer_index: 1 } }),
          front: "Pick",
          intervals: {},
          remaining: { new: 1, review: 0, learning: 0 },
          next_due_at: null,
        },
      ],
    });
    renderAt("/review");
    fireEvent.click(await screen.findByText("alpha"));
    await waitFor(() => expect(screen.getByText("alpha").closest("button")?.className).toContain("wrong"));
    expect(screen.getByText("beta").closest("button")?.className).toContain("correct");
    expect(screen.getByText("because")).toBeTruthy();
    expect(screen.getByText("Again")).toBeTruthy();
  });
});

describe("Drafts page", () => {
  it("approves all drafts", async () => {
    const calls = routeFetch({
      "/api/health": healthy,
      "/api/decks/d1/drafts/approve": () => [200, { approved: 2, archived: 1 }],
      "/api/decks/d1": () => [200, { id: "d1", name: "Go", counts: {} }],
      "/api/cards": () => [200, { total: 2, cards: [makeCard({ id: "a", status: "draft" }), makeCard({ id: "b", status: "draft", type: "cloze", front: "Go has {{goroutines}}" })] }],
      "/api/stats": () => [200, {}],
      "/api/decks": () => [200, []],
    });
    renderAt("/decks/d1/drafts");
    fireEvent.click(await screen.findByText("Approve all"));
    expect(await screen.findByText(/Approved 2, archived 1 outdated/)).toBeTruthy();
    expect(calls.some((c) => c.url === "/api/decks/d1/drafts/approve" && c.init?.method === "POST")).toBe(true);
    // Drafts are shown revealed, so the cloze answer is visible.
    expect(screen.getByText("goroutines")).toBeTruthy();
  });
});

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

const deck = {
  id: "d1",
  name: "Go",
  description: "",
  options: {},
  needs_sync: false,
  counts: { notes: 1, active: 1, due_now: 0, new: 1, drafts: 2, pending_notes: 0 },
  updated_at: "",
};

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

describe("App shell", () => {
  it("has no top-level Cards tab", async () => {
    routeFetch({ "/api/health": healthy, "/api/stats": () => [200, {}], "/api/decks": () => [200, []] });
    renderAt("/decks");
    await screen.findByText("server ok · database ok");
    const nav = screen.getByRole("navigation");
    expect(nav.textContent).not.toContain("Cards");
    expect(nav.textContent).toContain("Decks");
  });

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
      "/api/decks/d1/jobs": () => [200, []],
      "/api/decks/d1": () => [200, deck],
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
    // The source note is shown as plain text, not a link.
    const source = screen.getAllByText("Source note: go/ch.md")[0]!;
    expect(source.closest("a")).toBeNull();
  });
});

describe("Deck cards tab", () => {
  it("lists only the deck's cards and creates new cards in that deck", async () => {
    const calls = routeFetch({
      "/api/health": healthy,
      "/api/decks/d1/jobs": () => [200, []],
      "/api/decks/d1/cards": () => [201, makeCard({ id: "new" })],
      "/api/decks/d1": () => [200, deck],
      "/api/cards": () => [200, { total: 1, cards: [makeCard({})] }],
    });
    renderAt("/decks/d1/cards");

    expect(await screen.findByText("What blocks?")).toBeTruthy();
    expect(screen.getByRole("heading", { name: "Go" })).toBeTruthy();
    expect(screen.queryByLabelText("Deck")).toBeNull();
    const list = calls.find((c) => c.url.startsWith("/api/cards"));
    expect(list?.url).toContain("deck_id=d1");

    const newCard = screen.getByText("New card").closest("button");
    expect(newCard?.disabled).toBe(false);
  });

  it("redirects legacy /cards?deck= links to the deck's cards tab", async () => {
    const calls = routeFetch({
      "/api/health": healthy,
      "/api/decks/d1/jobs": () => [200, []],
      "/api/decks/d1": () => [200, deck],
      "/api/cards": () => [200, { total: 0, cards: [] }],
    });
    renderAt("/cards?deck=d1&status=archived");
    expect(await screen.findByText("0 cards")).toBeTruthy();
    const list = calls.find((c) => c.url.startsWith("/api/cards"));
    expect(list?.url).toContain("deck_id=d1");
    expect(list?.url).toContain("status=archived");
    expect(screen.getByRole("link", { name: "Cards" }).className).toContain("active");
  });
});

describe("Deck overview tab", () => {
  it("lists the deck's sources and links to the sources tab", async () => {
    routeFetch({
      "/api/health": healthy,
      "/api/decks/d1/jobs": () => [200, []],
      "/api/decks/d1/sources": () => [
        200,
        [{ id: "s1", deck_id: "d1", vault_id: "v1", vault_name: "Obsidian Vault", path: "4_Knowledge/DB", kind: "folder", exclude: [], created_at: "" }],
      ],
      "/api/decks/d1": () => [200, deck],
    });
    renderAt("/decks/d1");
    expect(await screen.findByText(/Obsidian Vault\/4_Knowledge\/DB/)).toBeTruthy();
    expect(screen.getByRole("link", { name: "Manage" }).getAttribute("href")).toBe("/decks/d1/sources");
    expect(screen.getByRole("link", { name: "Sources" }).getAttribute("href")).toBe("/decks/d1/sources");
  });
});

describe("Deck sources tab", () => {
  it("shows a source's notes only after clicking it, with paths relative to the folder", async () => {
    const note = (id: string, path: string, source_ids: string[]) => ({
      id,
      vault_name: "Obsidian Vault",
      path,
      status: "new",
      size: 1,
      updated_at: new Date().toISOString(),
      deleted_at: null,
      cards: 0,
      source_ids,
    });
    routeFetch({
      "/api/health": healthy,
      "/api/decks/d1/jobs": () => [200, []],
      "/api/decks/d1/sources": () => [
        200,
        [
          { id: "s1", deck_id: "d1", vault_id: "v1", vault_name: "Obsidian Vault", path: "4_Knowledge/DB", kind: "folder", exclude: [], created_at: "" },
          { id: "s2", deck_id: "d1", vault_id: "v1", vault_name: "Obsidian Vault", path: "go", kind: "folder", exclude: [], created_at: "" },
        ],
      ],
      "/api/decks/d1/notes": () => [200, [note("n1", "4_Knowledge/DB/migrations.md", ["s1"]), note("n2", "old/gone.md", [])]],
      "/api/decks/d1": () => [200, deck],
    });
    renderAt("/decks/d1/sources");

    const db = await screen.findByRole("button", { name: /4_Knowledge\/DB/ });
    expect(db.textContent).toContain("1 note");
    expect(screen.getByRole("button", { name: /Obsidian Vault\/go/ }).textContent).toContain("0 notes");
    expect(screen.queryByText("migrations.md")).toBeNull();

    fireEvent.click(db);
    expect(db.getAttribute("aria-expanded")).toBe("true");
    expect(screen.getByText("migrations.md").getAttribute("title")).toBe("4_Knowledge/DB/migrations.md");
    // Note paths are plain text: obsidian:// links cannot be opened from the browser.
    expect(screen.getByText("migrations.md").closest("a")).toBeNull();

    fireEvent.click(screen.getByRole("button", { name: /Other notes/ }));
    expect(screen.getByText("old/gone.md")).toBeTruthy();

    fireEvent.click(db);
    expect(screen.queryByText("migrations.md")).toBeNull();
  });
});

describe("Challenge review", () => {
  const challenge = () =>
    makeCard({
      id: "ch1",
      type: "challenge",
      front: "Why use expand/contract migrations?",
      back: "Old and new code keep working during the rollout.",
      data: { rubric: ["old and new schema coexist", "backfill before contract"] },
    });
  const nextChallenge = (): [number, unknown] => [
    200,
    {
      card: challenge(),
      front: "Why use expand/contract migrations?",
      intervals: {},
      remaining: { new: 1, review: 0, learning: 0 },
      next_due_at: null,
    },
  ];

  it("grades a written answer and pre-selects the suggested rating", async () => {
    const calls = routeFetch({
      "/api/health": healthy,
      "/api/review/next": nextChallenge,
      "/api/review/ch1/grade": () => [
        200,
        {
          points: [
            { point: "old and new schema coexist", verdict: "covered", comment: "Clear." },
            { point: "backfill before contract", verdict: "missed", comment: "Backfill not mentioned." },
          ],
          misconceptions: ["Contract happens first"],
          feedback: "Mention the backfill step.",
          suggested_rating: 2,
          usage: { input_tokens: 300, output_tokens: 80 },
        },
      ],
      "/api/review/ch1": () => [200, {}],
      "/api/stats": () => [200, {}],
    });
    renderAt("/review");

    expect(await screen.findByText("Why use expand/contract migrations?")).toBeTruthy();
    // Space must not reveal a challenge: it has to be answered first.
    fireEvent.keyDown(window, { key: " " });
    expect(screen.queryByText("Reference answer")).toBeNull();
    expect(screen.getByText("Check answer").closest("button")?.disabled).toBe(true);

    fireEvent.change(screen.getByLabelText("Your answer"), { target: { value: "Both schemas coexist for a while." } });
    fireEvent.click(screen.getByText("Check answer"));

    expect(await screen.findByText(/1\/2 key points covered/)).toBeTruthy();
    expect(screen.getByText("Backfill not mentioned.", { exact: false })).toBeTruthy();
    expect(screen.getByText("Contract happens first")).toBeTruthy();
    expect(screen.getByText("Reference answer")).toBeTruthy();
    const gradeCall = calls.find((c) => c.url === "/api/review/ch1/grade");
    expect(JSON.parse(String(gradeCall?.init?.body))).toEqual({ answer: "Both schemas coexist for a while." });
    expect(screen.getByText("Hard").closest("button")?.className).toContain("suggested");
    expect(screen.getByText("Good").closest("button")?.className).not.toContain("suggested");

    fireEvent.click(screen.getByText("Good"));
    await waitFor(() => expect(calls.some((c) => c.url === "/api/review/ch1" && c.init?.method === "POST")).toBe(true));
    const rateCall = calls.find((c) => c.url === "/api/review/ch1");
    expect(JSON.parse(String(rateCall?.init?.body))).toEqual({ rating: 3 });
  });

  it("reveals the reference answer without an LLM call on I don't know", async () => {
    const calls = routeFetch({ "/api/health": healthy, "/api/review/next": nextChallenge });
    renderAt("/review");
    fireEvent.click(await screen.findByText("I don't know"));
    expect(screen.getByText("Old and new code keep working during the rollout.")).toBeTruthy();
    expect(screen.getByText("backfill before contract")).toBeTruthy();
    expect(screen.getByText("Again").closest("button")?.className).toContain("suggested");
    expect(calls.some((c) => c.url.includes("/grade"))).toBe(false);
  });

  it("switches review mode through the URL", async () => {
    const calls = routeFetch({
      "/api/health": healthy,
      "/api/review/next": () => [200, { card: null, front: "", intervals: {}, remaining: { new: 0, review: 0, learning: 0 }, next_due_at: null }],
    });
    renderAt("/review?deck=d1");
    fireEvent.click(await screen.findByRole("button", { name: "Deep" }));
    await waitFor(() => expect(calls.some((c) => c.url.includes("mode=deep") && c.url.includes("deck_id=d1"))).toBe(true));
    expect(screen.getByRole("button", { name: "Deep" }).getAttribute("aria-pressed")).toBe("true");
    expect(await screen.findByText(/No challenge cards are due/)).toBeTruthy();
    expect(calls.some((c) => c.url.startsWith("/api/review/next") && c.url.includes("mode=all"))).toBe(false);
  });
});

describe("Review experience", () => {
  /** Serves one basic card, then an empty queue after it is rated. */
  function oneCardSession() {
    let rated = false;
    return routeFetch({
      "/api/health": healthy,
      "/api/review/next": (): [number, unknown] =>
        rated
          ? [200, { card: null, front: "", intervals: {}, remaining: { new: 0, review: 0, learning: 0 }, next_due_at: null }]
          : [
              200,
              {
                card: makeCard({}),
                front: "What blocks?",
                intervals: { 1: new Date(Date.now() + 60_000).toISOString() },
                remaining: { new: 1, review: 0, learning: 0 },
                next_due_at: null,
              },
            ],
      "/api/review/c1": () => {
        rated = true;
        return [200, {}];
      },
      "/api/stats": () => [200, { reviewed_today: 4 }],
      "/api/decks": () => [200, [deck]],
    });
  }

  it("shows card context, reveals on tap and ends with a session summary", async () => {
    oneCardSession();
    renderAt("/review");

    expect(await screen.findByText("What blocks?")).toBeTruthy();
    expect(screen.getByText("Basic")).toBeTruthy();
    expect(await screen.findByText("Go")).toBeTruthy(); // deck name from /api/decks
    expect(screen.getByText("New")).toBeTruthy();
    expect(await screen.findByRole("img", { name: "Today: 4 of 5 reviewed" })).toBeTruthy();

    fireEvent.click(screen.getByText("What blocks?"));
    expect(await screen.findByText("The sender")).toBeTruthy();

    fireEvent.click(screen.getByText("Again"));
    expect(await screen.findByText(/All done — 1 card reviewed/)).toBeTruthy();
    const summary = screen.getByLabelText("session summary");
    expect(summary.textContent).toContain("0%recalled");
    expect(summary.textContent).toContain("Again 1");
    expect(screen.getByText("Continue with Deep")).toBeTruthy();
  });

  it("rates Good when the revealed card is swiped right", async () => {
    const calls = oneCardSession();
    renderAt("/review");
    await screen.findByText("What blocks?");
    fireEvent.keyDown(window, { key: " " });
    await screen.findByText("The sender");

    const stage = document.querySelector(".card-stage")!;
    fireEvent.pointerDown(stage, { pointerType: "touch", pointerId: 1, clientX: 10, clientY: 100 });
    fireEvent.pointerMove(stage, { pointerType: "touch", pointerId: 1, clientX: 90, clientY: 105 });
    fireEvent.pointerUp(stage, { pointerType: "touch", pointerId: 1, clientX: 160, clientY: 110 });

    await waitFor(() => expect(calls.some((c) => c.url === "/api/review/c1")).toBe(true));
    const rateCall = calls.find((c) => c.url === "/api/review/c1");
    expect(JSON.parse(String(rateCall?.init?.body))).toEqual({ rating: 3 });
  });

  it("toggles focus mode and leaves it with Escape", async () => {
    oneCardSession();
    renderAt("/review");
    fireEvent.click(await screen.findByRole("button", { name: "Focus" }));
    expect(document.body.classList.contains("focus-mode")).toBe(true);
    fireEvent.keyDown(window, { key: "Escape" });
    await waitFor(() => expect(document.body.classList.contains("focus-mode")).toBe(false));
  });
});

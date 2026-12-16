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
    if (url === "/api/auth/me" && !routes[url]) return new Response(JSON.stringify({ user: { id: "u1", name: "Test user", email: "test@example.com" }, csrf_token: "csrf-test" }), { status: 200 });
    const key = Object.keys(routes).find((k) => url.startsWith(k));
    if (!key) return new Response(JSON.stringify({ error: { code: "x", message: `no route ${url}` } }), { status: 404 });
    const [status, body] = routes[key]!(init);
    return new Response(body === undefined ? null : JSON.stringify(body), { status });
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
  is_mock: false,
  counts: { notes: 1, active: 1, stale: 0, due_now: 0, new: 1, drafts: 2, pending_notes: 0 },
  updated_at: "",
};

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

describe("App shell", () => {
  it("sets the theme from Settings next to the interface language", async () => {
    routeFetch({
      "/api/health": healthy,
      "/api/settings": () => [500, { error: { code: "x", message: "skip" } }],
      "/api/tokens": () => [200, []],
    });
    renderAt("/settings");
    const theme = (await screen.findByRole("combobox", { name: "Theme" })) as HTMLSelectElement;
    expect(theme.value).toBe("system");
    // Both per-device preferences live in the same Interface group; the top bar has no theme button.
    expect(theme.closest(".interface-grid")?.textContent).toContain("Interface language");
    expect(screen.queryByRole("button", { name: /Theme/ })).toBeNull();

    fireEvent.change(theme, { target: { value: "dark" } });
    expect(document.documentElement.dataset.theme).toBe("dark");
    expect(localStorage.getItem("vaultdeck.theme")).toBe("dark");
    fireEvent.change(theme, { target: { value: "system" } });
    expect(document.documentElement.dataset.theme).toBeUndefined();
    expect(localStorage.getItem("vaultdeck.theme")).toBeNull();
  });

  it("has no top-level Cards tab", async () => {
    routeFetch({ "/api/health": healthy, "/api/stats": () => [200, {}], "/api/decks": () => [200, []] });
    renderAt("/decks");
    await screen.findByRole("button", { name: "Account menu" });
    const nav = screen.getByRole("navigation");
    expect(nav.textContent).not.toContain("Cards");
    expect(nav.textContent).toContain("Decks");
  });

  it("replaces health text with an account menu in the sidebar", async () => {
    routeFetch({ "/api/health": healthy });
    renderAt("/nowhere");
    const avatar = await screen.findByRole("button", { name: "Account menu" });
    expect(avatar.closest(".sidebar")).toBeTruthy();
    expect(avatar.getAttribute("aria-expanded")).toBe("false");
    expect(screen.queryByText(/server ok/)).toBeNull();
    expect(screen.getByText(/Version dev/)).toBeTruthy();
    fireEvent.click(avatar);
    expect(screen.getByRole("menuitem", { name: "Settings" })).toBeTruthy();
    expect(screen.getByRole("menuitem", { name: "Sign out" })).toBeTruthy();
    fireEvent.keyDown(document, { key: "Escape" });
    expect(screen.queryByRole("menu")).toBeNull();
    expect(document.activeElement).toBe(avatar);
    fireEvent.click(avatar);
    fireEvent.pointerDown(document.body);
    expect(screen.queryByRole("menu")).toBeNull();
  });

  it("shows the Google photo and falls back to initials when it cannot load", async () => {
    routeFetch({
      "/api/auth/me": () => [200, { user: { id: "u1", name: "Test user", email: "test@example.com", picture: "https://example.com/avatar.jpg" }, csrf_token: "csrf-test" }],
    });
    renderAt("/nowhere");
    const avatar = await screen.findByRole("button", { name: "Account menu" });
    const image = avatar.querySelector("img")!;
    expect(image.getAttribute("src")).toBe("https://example.com/avatar.jpg");
    expect(image.getAttribute("referrerpolicy")).toBe("no-referrer");
    fireEvent.error(image);
    expect(avatar.querySelector("img")).toBeNull();
    expect(avatar.querySelector(".account-avatar")?.textContent).toBe("TU");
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
    // Selecting the cloze draft previews its revealed deletion in the inspector.
    fireEvent.click(screen.getByText("Go has {{goroutines}}"));
    expect(screen.getAllByText("goroutines").length).toBeGreaterThan(0);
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

    expect((await screen.findAllByText("What blocks?")).length).toBeGreaterThan(0);
    expect(screen.getByRole("heading", { name: "Go" })).toBeTruthy();
    expect(screen.queryByLabelText("Deck")).toBeNull();
    const list = calls.find((c) => c.url.startsWith("/api/cards"));
    expect(list?.url).toContain("deck_id=d1");

    const newCard = screen.getByRole("button", { name: /\+ New card/ });
    expect((newCard as HTMLButtonElement).disabled).toBe(false);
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
    expect(await screen.findByTitle("Obsidian Vault/4_Knowledge/DB")).toBeTruthy();
    expect(screen.getByRole("link", { name: /Manage/ }).getAttribute("href")).toBe("/decks/d1/sources");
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
    expect((await screen.findAllByText("Go")).length).toBeGreaterThan(0); // deck name from /api/decks
    expect(screen.getByText("New")).toBeTruthy();
    expect(await screen.findByRole("img", { name: "Today: 4 of 5 reviewed" })).toBeTruthy();

    fireEvent.click(document.querySelector(".review-scroll")!);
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

describe("Dashboard", () => {
  const days = (n: number, end: string, f: (i: number) => object) =>
    Array.from({ length: n }, (_, i) => {
      const d = new Date(Date.parse(`${end}T00:00:00Z`) - (n - 1 - i) * 86_400_000);
      return { date: d.toISOString().slice(0, 10), ...f(i) };
    });

  const stats = {
    today: "2026-11-14",
    due_now: 3,
    new_available: 5,
    reviewed_today: 0,
    remaining_today: { new: 2, learning: 1, review: 3 },
    streak_days: 4,
    best_streak: 9,
    retention_30d: 0.87,
    target_retention: 0.9,
    active_cards: 20,
    drafts: 0,
    memory_bank: 13,
    maturity: { new: 5, learning: 2, young: 8, mature: 5, matured_week: 2 },
    forecast: days(14, "2026-11-27", (i) => ({ count: i === 4 ? 30 : 1 })),
    history: [{ date: "2026-11-13", count: 12 }, { date: "2026-11-12", count: 4 }],
    ratings_by_day: days(30, "2026-11-14", (i) => ({ again: i % 3, hard: 0, good: 2, easy: 0 })),
    retention_weekly: [
      { week: "2026-10-26", reviews: 10, rate: 0.8 },
      { week: "2026-11-02", reviews: 12, rate: 0.92 },
    ],
  };

  it("shows today's goal, activity, maturity, retention, ratings and forecast", async () => {
    routeFetch({
      "/api/health": healthy,
      "/api/stats": () => [200, stats],
      "/api/decks": () => [200, [{ ...deck, counts: { ...deck.counts, active: 4, stale: 0, mature: 1 } }]],
    });
    renderAt("/");
    expect(await screen.findByText("6 cards left today")).toBeTruthy();
    expect(screen.getByText("Review today to keep your 4-day streak.")).toBeTruthy();
    expect(screen.getByRole("img", { name: "Today: 0 of 6 reviewed" })).toBeTruthy();
    expect(screen.getByRole("img", { name: "Review activity: 2 active days in the last year" })).toBeTruthy();
    expect(screen.getByText("+2 matured this week")).toBeTruthy();
    expect(screen.getByRole("img", { name: "New 5, Learning 2, Young 8, Mature 5" })).toBeTruthy();
    expect(screen.getByText("25% mastered")).toBeTruthy();
    expect(screen.getByText("target 90%")).toBeTruthy();
    expect(screen.getByRole("img", { name: "Reviews per day for the last 30 days, by rating" })).toBeTruthy();
    expect(screen.getByText(/Busiest day: Wed, Nov 18 with 30 reviews/)).toBeTruthy();
    expect(screen.getByText("13")).toBeTruthy();
  });

  it("explains empty charts on a fresh install", async () => {
    routeFetch({
      "/api/health": healthy,
      "/api/stats": () => [
        200,
        {
          ...stats,
          remaining_today: { new: 0, learning: 0, review: 0 },
          streak_days: 0,
          best_streak: 0,
          retention_30d: null,
          memory_bank: 0,
          maturity: { new: 0, learning: 0, young: 0, mature: 0, matured_week: 0 },
          forecast: days(14, "2026-11-27", () => ({ count: 0 })),
          history: [],
          ratings_by_day: days(30, "2026-11-14", () => ({ again: 0, hard: 0, good: 0, easy: 0 })),
          retention_weekly: [],
        },
      ],
      "/api/decks": () => [200, []],
    });
    renderAt("/");
    expect(await screen.findByText("Nothing due today")).toBeTruthy();
    expect(screen.getByText("No active cards yet.")).toBeTruthy();
    expect(screen.getByText("No reviews in the last 30 days.")).toBeTruthy();
    expect(screen.getByText("Nothing scheduled yet.")).toBeTruthy();
    expect(screen.getByText(/Appears once cards you already learned/)).toBeTruthy();
  });
});

describe("Developer mock data", () => {
  const base = {
    "/api/health": healthy,
    "/api/settings": (): [number, unknown] => [500, { error: { code: "x", message: "skip" } }],
    "/api/tokens": (): [number, unknown] => [200, []],
  };

  it("is hidden when the server runs without dev tools", async () => {
    const calls = routeFetch(base);
    renderAt("/settings");
    await screen.findByRole("button", { name: "Obsidian plugin tokens" });
    await waitFor(() => expect(calls.some((c) => c.url === "/api/dev/mock")).toBe(true));
    expect(screen.queryByRole("button", { name: "Developer" })).toBeNull();
  });

  it("generates, resets, and deletes mock data via confirm modal", async () => {
    let summary = { decks: 0, cards: 0, reviews: 0 };
    const calls = routeFetch({
      ...base,
      "/api/dev/mock/reset": () => {
        summary = { decks: 3, cards: 50, reviews: 600 };
        return [200, summary];
      },
      "/api/dev/mock": (init) => {
        if (init?.method === "POST") summary = { decks: 3, cards: 50, reviews: 600 };
        if (init?.method === "DELETE") {
          const deleted = summary;
          summary = { decks: 0, cards: 0, reviews: 0 };
          return [200, deleted];
        }
        return [init?.method === "POST" ? 201 : 200, summary];
      },
    });
    renderAt("/settings");

    fireEvent.click(await screen.findByRole("button", { name: "Developer" }));
    fireEvent.click(await screen.findByRole("button", { name: "Generate mock data" }));
    expect(await screen.findByText("Mock data: 3 decks, 50 cards, 600 reviews.")).toBeTruthy();
    expect((screen.getByRole("button", { name: "Generate mock data" }) as HTMLButtonElement).disabled).toBe(true);

    // Reset via confirmation modal
    fireEvent.click(screen.getByRole("button", { name: "Reset mock data" }));
    const resetButtons = screen.getAllByRole("button", { name: "Reset mock data" });
    fireEvent.click(resetButtons[resetButtons.length - 1]!);
    await waitFor(() => expect(calls.some((c) => c.url === "/api/dev/mock/reset" && c.init?.method === "POST")).toBe(true));

    // Delete via confirmation modal
    fireEvent.click(screen.getByRole("button", { name: "Delete mock data" }));
    const deleteButtons = screen.getAllByRole("button", { name: "Delete mock data" });
    fireEvent.click(deleteButtons[deleteButtons.length - 1]!);
    expect(await screen.findByText("No mock data.")).toBeTruthy();
    expect(calls.filter((c) => c.url === "/api/dev/mock").map((c) => c.init?.method ?? "GET")).toEqual(
      expect.arrayContaining(["GET", "POST", "DELETE"]),
    );
  });
});

describe("Interface language", () => {
  afterEach(() => {
    localStorage.removeItem("vaultdeck.lang");
    document.documentElement.lang = "";
  });

  it("switches to Vietnamese from Settings and remembers it", async () => {
    routeFetch({
      "/api/health": healthy,
      "/api/settings": () => [500, { error: { code: "x", message: "skip" } }],
      "/api/tokens": () => [200, []],
    });
    renderAt("/settings");
    fireEvent.change(await screen.findByRole("combobox", { name: "Interface language" }), { target: { value: "vi" } });
    expect(await screen.findByRole("heading", { name: "Cài đặt" })).toBeTruthy();
    expect(screen.getByRole("navigation", { name: "Primary" }).textContent).toContain("Ôn tập");
    expect(localStorage.getItem("vaultdeck.lang")).toBe("vi");
    expect(document.documentElement.lang).toBe("vi");
  });

  it("renders the dashboard in the saved language", async () => {
    localStorage.setItem("vaultdeck.lang", "vi");
    routeFetch({
      "/api/health": healthy,
      "/api/stats": () => [
        200,
        {
          today: "2026-11-14",
          due_now: 1,
          new_available: 2,
          reviewed_today: 0,
          remaining_today: { new: 2, learning: 0, review: 1 },
          streak_days: 3,
          best_streak: 5,
          retention_30d: null,
          target_retention: 0.9,
          active_cards: 3,
          drafts: 0,
          memory_bank: 1,
          maturity: { new: 2, learning: 0, young: 1, mature: 0, matured_week: 0 },
          forecast: [],
          history: [],
          ratings_by_day: [],
          retention_weekly: [],
        },
      ],
      "/api/decks": () => [200, []],
    });
    renderAt("/");
    expect(await screen.findByText("Còn 3 thẻ hôm nay")).toBeTruthy();
    expect(screen.getByText("Ôn hôm nay để giữ chuỗi 3 ngày.")).toBeTruthy();
    expect(screen.getByRole("link", { name: "Bắt đầu ôn" })).toBeTruthy();
  });
});


describe("Authentication and vault management", () => {
  it("returns to sign-in when a protected API reports an expired session", async () => {
    routeFetch({
      "/api/health": healthy,
      "/api/decks": () => [401, { error: { code: "unauthorized", message: "Session expired" } }],
      "/api/auth/status": () => [200, { configured: true }],
    });
    renderAt("/decks");
    expect(await screen.findByRole("link", { name: "Continue with Google" })).toBeTruthy();
    expect(screen.queryByRole("textbox", { name: "New deck name" })).toBeNull();
  });

  it("shows Google sign-in and does not fetch private content before authentication", async () => {
    const calls = routeFetch({
      "/api/auth/me": () => [401, { error: { code: "unauthorized", message: "Sign in" } }],
      "/api/auth/status": () => [200, { configured: true }],
    });
    renderAt("/decks");
    expect((await screen.findByRole("link", { name: "Continue with Google" })).getAttribute("href")).toBe("/api/auth/google/start");
    expect(calls.some((c) => c.url === "/api/decks")).toBe(false);
  });

  it("explains missing server configuration without exposing private content", async () => {
    routeFetch({
      "/api/auth/me": () => [401, { error: { code: "unauthorized", message: "Sign in" } }],
      "/api/auth/status": () => [200, { configured: false }],
    });
    renderAt("/");
    expect(await screen.findByText(/Google sign-in is not configured/)).toBeTruthy();
    expect(screen.queryByRole("link", { name: "Continue with Google" })).toBeNull();
  });

  it("sends CSRF protection on logout and unmounts private screens", async () => {
    const calls = routeFetch({
      "/api/health": healthy,
      "/api/decks": () => [200, [deck]],
      "/api/auth/logout": () => [204, undefined],
      "/api/auth/status": () => [200, { configured: true }],
    });
    renderAt("/decks");
    await screen.findAllByText("Go");
    fireEvent.click(screen.getByRole("button", { name: "Account menu" }));
    fireEvent.click(screen.getByRole("menuitem", { name: "Sign out" }));
    await screen.findByRole("link", { name: "Continue with Google" });
    const call = calls.find((c) => c.url === "/api/auth/logout");
    expect(new Headers(call?.init?.headers).get("X-CSRF-Token")).toBe("csrf-test");
    expect(screen.queryByText("Go")).toBeNull();
  });

  it("lists connected vaults and saves their readable names", async () => {
    const calls = routeFetch({
      "/api/health": healthy,
      "/api/vaults/v1": () => [204, undefined],
      "/api/vaults": () => [200, [{ id: "v1", name: "Study", notes: 2, last_seen_at: new Date().toISOString(), decks: [{ id: "d1", name: "Go" }] }]],
    });
    renderAt("/vaults");
    const input = await screen.findByRole("textbox", { name: "Vault name" });
    fireEvent.change(input, { target: { value: "My learning notes" } });
    fireEvent.click(screen.getByRole("button", { name: "Save name" }));
    await waitFor(() => expect(calls.some((c) => c.url === "/api/vaults/v1" && c.init?.method === "PATCH")).toBe(true));
    const call = calls.find((c) => c.url === "/api/vaults/v1");
    expect(JSON.parse(String(call?.init?.body))).toEqual({ name: "My learning notes" });
  });

  it("shows the release version from window.__CONFIG__ and flags server drift", async () => {
    const win = window as unknown as { __CONFIG__?: { API_URL?: string; APP_VERSION?: string } };
    win.__CONFIG__ = { API_URL: "", APP_VERSION: "v1.2.3" };
    try {
      routeFetch({
        "/api/health": () => [200, { status: "ok", database: "ok", version: "v1.1.0" }],
        "/api/decks": () => [200, []],
        "/api/vaults": () => [200, []],
      });
      renderAt("/decks");
      expect(await screen.findByText(/Version v1\.2\.3/)).toBeTruthy();
      const serverNote = await screen.findByText(/· server v1\.1\.0/);
      expect(serverNote.closest(".sidebar-version")?.classList.contains("version-mismatch")).toBe(true);
    } finally {
      win.__CONFIG__ = undefined;
    }
  });
});

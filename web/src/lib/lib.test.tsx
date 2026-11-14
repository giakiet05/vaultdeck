import { describe, expect, it } from "vitest";
import { render } from "@testing-library/react";
import { formatInterval, parseCloze, timeAgo } from "./format";
import { Markdown } from "./markdown";
import { toInput } from "../components/CardEditor";
import { formatDuration } from "../components/ReviewWidgets";
import { classifyGesture } from "./swipe";
import { addDays, heatLevel, isoDay, longDay, parseDay } from "../components/Charts";
import { heavyDay } from "../pages/Dashboard";
import { applyTheme, loadTheme, nextTheme, parseTheme, saveTheme, THEME_KEY } from "./theme";

describe("formatInterval", () => {
  const now = new Date("2026-11-13T00:00:00Z");
  it.each([
    [30_000, "<1m"],
    [10 * 60_000, "10m"],
    [3 * 3600_000, "3h"],
    [4 * 86_400_000, "4d"],
    [60 * 86_400_000, "2mo"],
    [500 * 86_400_000, "1.4y"],
  ])("%d ms -> %s", (ms, want) => {
    expect(formatInterval(new Date(now.getTime() + ms), now)).toBe(want);
  });
});

describe("timeAgo", () => {
  it("handles null and recent times", () => {
    const now = new Date("2026-11-13T12:00:00Z");
    expect(timeAgo(null, now)).toBe("never");
    expect(timeAgo("2026-11-13T11:59:30Z", now)).toBe("just now");
    expect(timeAgo("2026-11-11T12:00:00Z", now)).toBe("2 days ago");
  });
});

describe("parseCloze", () => {
  it("splits deletions", () => {
    expect(parseCloze("Go has {{goroutines}} and {{channels}}.")).toEqual([
      { text: "Go has ", hidden: false },
      { text: "goroutines", hidden: true },
      { text: " and ", hidden: false },
      { text: "channels", hidden: true },
      { text: ".", hidden: false },
    ]);
  });
});

describe("Markdown", () => {
  it("renders code, lists and inline styles without HTML injection", () => {
    const { container } = render(
      <Markdown text={"Use `make(chan int)` **always**\n- one\n- *two*\n```go\nx := 1\n```\n<img src=x onerror=alert(1)>"} />,
    );
    expect(container.querySelector("code")?.textContent).toBe("make(chan int)");
    expect(container.querySelector("strong")?.textContent).toBe("always");
    expect(container.querySelectorAll("li")).toHaveLength(2);
    expect(container.querySelector("em")?.textContent).toBe("two");
    expect(container.querySelector("pre code")?.textContent).toBe("x := 1");
    expect(container.querySelector("img")).toBeNull();
    expect(container.textContent).toContain("<img src=x onerror=alert(1)>");
  });
});

describe("CardEditor.toInput", () => {
  it("builds MCQ data and tags", () => {
    expect(toInput({ type: "mcq", front: "Q", back: "", options: "a\n\n b \n", answer: 1, rubric: "", tags: "go, , db" })).toEqual({
      type: "mcq",
      front: "Q",
      back: "",
      data: { options: ["a", "b"], answer_index: 1 },
      tags: ["go", "db"],
    });
    expect(toInput({ type: "basic", front: "Q", back: "A", options: "x", answer: 0, rubric: "p", tags: "" }).data).toEqual({});
  });

  it("builds challenge rubric from lines", () => {
    expect(
      toInput({ type: "challenge", front: "Why?", back: "Because", options: "x", answer: 0, rubric: " old and new coexist \n\nbackfill\n", tags: "" })
        .data,
    ).toEqual({ rubric: ["old and new coexist", "backfill"] });
  });
});

describe("classifyGesture", () => {
  it("separates taps, horizontal swipes and scrolls", () => {
    expect(classifyGesture(3, -4, 120)).toBe("tap");
    expect(classifyGesture(3, 2, 900)).toBeNull(); // long press is not a tap
    expect(classifyGesture(120, 20, 200)).toBe("right");
    expect(classifyGesture(-95, 10, 200)).toBe("left");
    expect(classifyGesture(60, 0, 200)).toBeNull(); // too short
    expect(classifyGesture(100, 90, 200)).toBeNull(); // diagonal, likely a scroll
    expect(classifyGesture(5, 300, 400)).toBeNull(); // vertical scroll
  });
});

describe("formatDuration", () => {
  it("formats m:ss", () => {
    expect(formatDuration(0)).toBe("0:00");
    expect(formatDuration(65_400)).toBe("1:05");
    expect(formatDuration(-5)).toBe("0:00");
  });
});

describe("chart helpers", () => {
  it("does day arithmetic in UTC across month ends", () => {
    expect(isoDay(addDays(parseDay("2026-11-30"), 1))).toBe("2026-12-01");
    expect(isoDay(addDays(parseDay("2026-03-01"), -1))).toBe("2026-02-28");
    expect(longDay("2026-11-14")).toBe("Sat, Nov 14");
  });

  it.each([
    [0, 10, 0],
    [1, 10, 1],
    [3, 10, 2],
    [7, 10, 3],
    [10, 10, 4],
    [5, 0, 0],
  ])("heat level of %i with max %i is %i", (count, max, want) => {
    expect(heatLevel(count, max)).toBe(want);
  });

  it("flags only a day far above the average", () => {
    const even = Array.from({ length: 14 }, (_, i) => ({ date: `d${i}`, count: 8 }));
    expect(heavyDay(even)).toBeNull();
    const spiky = even.map((d, i) => (i === 5 ? { ...d, count: 40 } : { ...d, count: 2 }));
    expect(heavyDay(spiky)).toEqual({ date: "d5", count: 40 });
    const small = even.map((d, i) => ({ ...d, count: i === 3 ? 6 : 0 }));
    expect(heavyDay(small)).toBeNull();
  });
});

describe("theme", () => {
  it("cycles System, Light, Dark", () => {
    expect(nextTheme("system")).toBe("light");
    expect(nextTheme("light")).toBe("dark");
    expect(nextTheme("dark")).toBe("system");
  });

  it("treats unknown stored values as system", () => {
    expect(parseTheme(null)).toBe("system");
    expect(parseTheme("purple")).toBe("system");
    expect(parseTheme("dark")).toBe("dark");
  });

  it("saves, loads and applies the preference", () => {
    saveTheme("dark");
    expect(loadTheme()).toBe("dark");
    applyTheme("dark");
    expect(document.documentElement.dataset.theme).toBe("dark");
    saveTheme("system");
    expect(localStorage.getItem(THEME_KEY)).toBeNull();
    applyTheme("system");
    expect(document.documentElement.dataset.theme).toBeUndefined();
  });
});

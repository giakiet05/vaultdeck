import { describe, expect, it } from "vitest";
import { render } from "@testing-library/react";
import { formatInterval, parseCloze, timeAgo } from "./format";
import { Markdown } from "./markdown";
import { toInput } from "../components/CardEditor";
import { formatDuration } from "../components/ReviewWidgets";
import { classifyGesture } from "./swipe";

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

import { useCallback, useEffect, useRef, useState } from "react";
import { Link, useSearchParams } from "react-router";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { api } from "../api";
import { CardFace } from "../components/CardFace";
import { QueueCounts, SessionSummary, TodayRing, emptyTally } from "../components/ReviewWidgets";
import type { SessionTally } from "../components/ReviewWidgets";
import { Badge, ErrorBox, Loading } from "../components/ui";
import { formatInterval } from "../lib/format";
import { SWIPE_DISTANCE, haptic, prefersReducedMotion, useSwipe } from "../lib/swipe";
import type { Grade, Rating, ReviewMode } from "../types";

const RATINGS: { r: Rating; label: string; cls: string }[] = [
  { r: 1, label: "Again", cls: "again" },
  { r: 2, label: "Hard", cls: "hard" },
  { r: 3, label: "Good", cls: "good" },
  { r: 4, label: "Easy", cls: "easy" },
];

const MODES: { mode: ReviewMode; label: string; hint: string }[] = [
  { mode: "all", label: "All", hint: "Every card type" },
  { mode: "quick", label: "Quick", hint: "Flashcards only, no LLM calls" },
  { mode: "deep", label: "Deep", hint: "Written challenges graded by the LLM" },
];

/** localStorage key remembering focus mode on this device. */
const FOCUS_KEY = "ofs.review.focus";
/** Duration of the swipe fly-out animation (ms); matches .leaving-* in styles.css. */
const FLY_OUT_MS = 160;

/** Reads the review mode from the URL, defaulting to "all". */
function parseMode(v: string | null): ReviewMode {
  return v === "quick" || v === "deep" ? v : "all";
}

/** Reads the remembered focus-mode flag; storage may be unavailable (private mode). */
function readFocus(): boolean {
  try {
    return localStorage.getItem(FOCUS_KEY) === "1";
  } catch {
    return false;
  }
}

/** Persists the focus-mode flag; failures only lose the preference. */
function writeFocus(on: boolean): void {
  try {
    localStorage.setItem(FOCUS_KEY, on ? "1" : "0");
  } catch {
    // Storage unavailable: focus mode still works for this visit.
  }
}

/**
 * Review session: one card at a time with reveal, rating and an end-of-session summary.
 * Challenge cards are answered in writing and graded by the LLM, which suggests a rating.
 * Keyboard: Space/Enter reveal, 1-4 rate, Ctrl+Enter submits a written answer, Esc leaves focus mode.
 * Touch: tap the card to reveal, swipe left for Again and right for Good.
 */
export function ReviewPage() {
  const [params, setParams] = useSearchParams();
  const deckId = params.get("deck") ?? undefined;
  const mode = parseMode(params.get("mode"));
  const qc = useQueryClient();
  const [revealed, setRevealed] = useState(false);
  const [answer, setAnswer] = useState("");
  // Grade of the current challenge; "skipped" when the learner chose "I don't know".
  const [graded, setGraded] = useState<Grade | "skipped" | null>(null);
  const [leaving, setLeaving] = useState<"left" | "right" | null>(null);
  const [focus, setFocus] = useState(readFocus);
  const [tally, setTally] = useState<SessionTally>(emptyTally);
  const startedAt = useRef<number | null>(null);

  const next = useQuery({
    queryKey: ["next", deckId, mode],
    queryFn: () => api.nextCard(deckId, mode),
    refetchOnWindowFocus: false,
  });
  const stats = useQuery({ queryKey: ["stats", deckId], queryFn: () => api.stats(deckId) });
  const decks = useQuery({ queryKey: ["decks"], queryFn: api.decks });

  useEffect(() => {
    document.body.classList.toggle("focus-mode", focus);
    return () => document.body.classList.remove("focus-mode");
  }, [focus]);

  /** Clears per-card state before the next card is shown. */
  const resetCard = () => {
    setRevealed(false);
    setAnswer("");
    setGraded(null);
    setLeaving(null);
  };

  const rate = useMutation({
    mutationFn: ({ id, r }: { id: string; r: Rating }) => api.rate(id, r),
    onSuccess: async (_res, { r }) => {
      resetCard();
      setTally((t) => ({ ...t, [r]: t[r] + 1 }));
      await qc.invalidateQueries({ queryKey: ["next", deckId, mode] });
      void qc.invalidateQueries({ queryKey: ["stats"] });
    },
    onError: () => setLeaving(null),
  });
  const grade = useMutation({
    mutationFn: ({ id, text }: { id: string; text: string }) => api.grade(id, text),
    onSuccess: (g) => {
      setGraded(g);
      setRevealed(true);
    },
  });

  const card = next.data?.card ?? null;
  if (card && startedAt.current === null) startedAt.current = Date.now();
  const isChallenge = card?.type === "challenge";
  // Basic, cloze and reversed reveal by tap/Space; MCQ reveals on pick, challenges after answering.
  const tapReveals = card !== null && card.type !== "mcq" && !isChallenge;
  const suggested: Rating | null = graded === "skipped" ? 1 : graded ? graded.suggested_rating : null;
  const done = tally[1] + tally[2] + tally[3] + tally[4];

  const onRate = useCallback(
    (r: Rating) => {
      if (card && revealed && !rate.isPending) {
        haptic();
        rate.mutate({ id: card.id, r });
      }
    },
    [card, revealed, rate],
  );

  /** Sends the written answer for grading. */
  const submitAnswer = useCallback(() => {
    if (card && answer.trim() !== "" && !grade.isPending) grade.mutate({ id: card.id, text: answer });
  }, [card, answer, grade]);

  const swipe = useSwipe({
    swipeEnabled: revealed && !rate.isPending && leaving === null,
    onGesture: (g) => {
      if (g === "tap") return; // handled by onClick, which also covers the mouse
      const dir = g;
      setLeaving(dir);
      const r: Rating = dir === "left" ? 1 : 3;
      window.setTimeout(() => onRate(r), prefersReducedMotion() ? 0 : FLY_OUT_MS);
    },
  });

  /** Toggles focus mode (hides the app bar) and remembers it on this device. */
  const toggleFocus = useCallback(() => {
    setFocus((f) => {
      writeFocus(!f);
      return !f;
    });
  }, []);

  useEffect(() => {
    /** Global keyboard shortcuts for the session. */
    const onKey = (e: KeyboardEvent) => {
      if (e.key === "Escape" && focus) {
        toggleFocus();
        return;
      }
      if (!card) return;
      if (e.target instanceof HTMLTextAreaElement) {
        if (e.key === "Enter" && (e.ctrlKey || e.metaKey)) {
          e.preventDefault();
          submitAnswer();
        }
        return;
      }
      if (e.target instanceof HTMLInputElement) return;
      if (!revealed && (e.key === " " || e.key === "Enter") && tapReveals) {
        e.preventDefault();
        setRevealed(true);
      } else if (revealed && ["1", "2", "3", "4"].includes(e.key)) {
        onRate(Number(e.key) as Rating);
      }
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [card, revealed, tapReveals, onRate, submitAnswer, focus, toggleFocus]);

  /** Switches the session mode, keeping the deck filter. */
  const setMode = (m: ReviewMode) => {
    const nextParams = new URLSearchParams(params);
    if (m === "all") nextParams.delete("mode");
    else nextParams.set("mode", m);
    resetCard();
    setParams(nextParams);
  };

  const remaining = next.data ? next.data.remaining.new + next.data.remaining.learning + next.data.remaining.review : 0;
  const top = (
    <div className="review-top">
      <div className="mode-switch" role="group" aria-label="Review mode">
        {MODES.map((m) => (
          <button key={m.mode} type="button" title={m.hint} aria-pressed={mode === m.mode} onClick={() => setMode(m.mode)}>
            {m.label}
          </button>
        ))}
      </div>
      <div className="review-top-right">
        {next.data && <QueueCounts rem={next.data.remaining} />}
        {stats.data && typeof stats.data.reviewed_today === "number" && (
          <TodayRing done={stats.data.reviewed_today} left={remaining} />
        )}
        <button
          type="button"
          className="focus-toggle small"
          aria-pressed={focus}
          title={focus ? "Leave focus mode (Esc)" : "Hide the app bar"}
          onClick={toggleFocus}
        >
          {focus ? "Exit focus" : "Focus"}
        </button>
      </div>
    </div>
  );

  // Keep the controls on screen while a mode change loads or fails.
  if (next.isPending || next.isError) {
    return (
      <section className="review">
        {top}
        {next.isPending ? <Loading what="Loading review" /> : <ErrorBox error={next.error} />}
      </section>
    );
  }

  if (!card) {
    return (
      <section className="review review-done">
        {top}
        <h1>All done{done > 0 ? ` — ${done} card${done === 1 ? "" : "s"} reviewed` : ""}</h1>
        {done > 0 && (
          <SessionSummary tally={tally} elapsedMs={Date.now() - (startedAt.current ?? Date.now())} mode={mode} onMode={setMode} />
        )}
        {next.data.next_due_at ? (
          <p className="muted">A learning card is due in {formatInterval(next.data.next_due_at)}. Come back then, or keep this tab open.</p>
        ) : mode === "deep" ? (
          <p className="muted">No challenge cards are due. Enable the Challenge type in a deck's options and Sync to generate some.</p>
        ) : (
          <p className="muted">Nothing is due right now. New cards unlock tomorrow according to your daily limit.</p>
        )}
        <div className="row">
          <button type="button" onClick={() => void next.refetch()}>
            Check again
          </button>
          {done === 0 && <Link to="/">Back to dashboard</Link>}
        </div>
      </section>
    );
  }

  const deckName = decks.data?.find((d) => d.id === card.deck_id)?.name;
  const dragHint = Math.min(1, Math.abs(swipe.dx) / SWIPE_DISTANCE);

  return (
    <section className={`review${revealed ? " is-revealed" : ""}`}>
      {top}

      <div
        key={card.id}
        className={`card-stage${tapReveals && !revealed ? " tappable" : ""}${leaving ? ` leaving-${leaving}` : ""}${swipe.dx !== 0 ? " dragging" : ""}`}
        style={swipe.dx !== 0 ? { transform: `translateX(${swipe.dx}px) rotate(${swipe.dx / 25}deg)` } : undefined}
        onClick={() => {
          if (tapReveals && !revealed) setRevealed(true);
        }}
        {...swipe.handlers}
      >
        {swipe.dx !== 0 && (
          <span className={`swipe-label ${swipe.dx < 0 ? "again" : "good"}`} style={{ opacity: dragHint }} aria-hidden>
            {swipe.dx < 0 ? "Again" : "Good"}
          </span>
        )}
        <CardFace card={card} front={next.data.front} revealed={revealed} onPick={() => setRevealed(true)} meta={{ deckName }} />
        {tapReveals && !revealed && <p className="tap-hint">Tap the card or press Space to reveal</p>}
      </div>

      {isChallenge && (
        <div className="challenge-answer">
          <label>
            Your answer
            <textarea
              value={answer}
              onChange={(e) => setAnswer(e.target.value)}
              rows={6}
              maxLength={4000}
              disabled={revealed || grade.isPending}
              placeholder="Explain in your own words…"
            />
          </label>
          {!revealed && (
            <div className="row wrap">
              <button type="button" className="primary" disabled={answer.trim() === "" || grade.isPending} onClick={submitAnswer}>
                {grade.isPending ? "Grading…" : "Check answer"} <kbd>Ctrl+Enter</kbd>
              </button>
              <button
                type="button"
                disabled={grade.isPending}
                onClick={() => {
                  setGraded("skipped");
                  setRevealed(true);
                }}
              >
                I don't know
              </button>
            </div>
          )}
          <ErrorBox error={grade.error} />
        </div>
      )}

      {graded && graded !== "skipped" && <GradePanel grade={graded} />}

      <ErrorBox error={rate.error} />

      <div className="rating-bar">
        {!revealed ? (
          tapReveals && (
            <button type="button" className="primary reveal" onClick={() => setRevealed(true)}>
              Show answer <kbd>Space</kbd>
            </button>
          )
        ) : (
          <>
            {suggested && <p className="muted small suggested-hint">Suggested rating is highlighted; pick another if you disagree.</p>}
            <p className="swipe-hint">Swipe ← Again · Good →</p>
            <div className="ratings">
              {RATINGS.map(({ r, label, cls }) => (
                <button
                  key={r}
                  type="button"
                  className={`rate ${cls}${suggested === r ? " suggested" : ""}${rate.isPending && rate.variables?.r === r ? " pending" : ""}`}
                  disabled={rate.isPending}
                  onClick={() => onRate(r)}
                >
                  <span className="rate-ivl">{next.data.intervals[r] ? formatInterval(next.data.intervals[r]!) : ""}</span>
                  {label} <kbd>{r}</kbd>
                  {suggested === r && <span className="rate-suggested">suggested</span>}
                </button>
              ))}
            </div>
          </>
        )}
      </div>
      {card.status === "stale" && <p className="muted small">This card's note changed; a newer version is waiting in drafts.</p>}
    </section>
  );
}

/** Shows the grader's verdict per key point, misconceptions and feedback. */
function GradePanel({ grade }: { grade: Grade }) {
  const covered = grade.points.filter((p) => p.verdict === "covered").length;
  return (
    <div className="grade-panel" aria-label="grading result">
      <p className="grade-summary">
        <strong>
          {covered}/{grade.points.length} key points covered.
        </strong>{" "}
        {grade.feedback}
      </p>
      <ul className="grade-points">
        {grade.points.map((p, i) => (
          <li key={i}>
            <Badge kind={p.verdict}>{p.verdict}</Badge>
            <span>
              <span className="grade-point">{p.point}</span>
              {p.comment && <span className="muted small"> — {p.comment}</span>}
            </span>
          </li>
        ))}
      </ul>
      {grade.misconceptions.length > 0 && (
        <div className="grade-misconceptions">
          <strong>Incorrect in your answer:</strong>
          <ul>
            {grade.misconceptions.map((m, i) => (
              <li key={i}>{m}</li>
            ))}
          </ul>
        </div>
      )}
      <p className="muted small">{(grade.usage.input_tokens + grade.usage.output_tokens).toLocaleString()} tokens</p>
    </div>
  );
}

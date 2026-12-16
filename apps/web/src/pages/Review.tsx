import { useCallback, useEffect, useRef, useState } from "react";
import { Link, useSearchParams } from "react-router";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { api } from "../api";
import { CardFace } from "../components/CardFace";
import { QueueCounts, SessionSummary, TodayRing, emptyTally } from "../components/ReviewWidgets";
import type { SessionTally } from "../components/ReviewWidgets";
import { Badge, ErrorBox, Loading } from "../components/ui";
import { useT } from "../i18n";
import type { MessageKey } from "../i18n";
import { formatInterval } from "../lib/format";
import { SWIPE_DISTANCE, haptic, prefersReducedMotion, useSwipe } from "../lib/swipe";
import type { Grade, Rating, ReviewMode } from "../types";

const RATINGS: { r: Rating; cls: string; sub: string }[] = [
  { r: 1, cls: "again", sub: "Forgot completely" },
  { r: 2, cls: "hard", sub: "Recalled with effort" },
  { r: 3, cls: "good", sub: "Solid recall" },
  { r: 4, cls: "easy", sub: "Instant & effortless" },
];

const MODES: { mode: ReviewMode; label: MessageKey; hint: MessageKey }[] = [
  { mode: "all", label: "review.modeAll", hint: "review.modeAllHint" },
  { mode: "quick", label: "review.modeQuick", hint: "review.modeQuickHint" },
  { mode: "deep", label: "review.modeDeep", hint: "review.modeDeepHint" },
];

const FOCUS_KEY = "vaultdeck.review.focus";
const FLY_OUT_MS = 160;

function parseMode(v: string | null): ReviewMode {
  return v === "quick" || v === "deep" ? v : "all";
}

function readFocus(): boolean {
  try {
    return localStorage.getItem(FOCUS_KEY) === "1";
  } catch {
    return false;
  }
}

function writeFocus(on: boolean): void {
  try {
    localStorage.setItem(FOCUS_KEY, on ? "1" : "0");
  } catch {
    // Storage unavailable: focus mode still works for this visit.
  }
}

/**
 * Viewport-locked Review session matching the VaultDeck mockup:
 * fixed top bar with progress bar, scrollable center stage (card sits high),
 * and pinned 2x2 solid-color FSRS rating dock that never leaves the screen.
 */
export function ReviewPage() {
  const { t } = useT();
  const [params, setParams] = useSearchParams();
  const deckId = params.get("deck") ?? undefined;
  const mode = parseMode(params.get("mode"));
  const qc = useQueryClient();
  const [revealed, setRevealed] = useState(false);
  const [answer, setAnswer] = useState("");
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
      setTally((prev) => ({ ...prev, [r]: prev[r] + 1 }));
      await qc.invalidateQueries({ queryKey: ["next", deckId, mode] });
      void qc.invalidateQueries({ queryKey: ["stats"] });
      void qc.invalidateQueries({ queryKey: ["decks"] });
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

  const submitAnswer = useCallback(() => {
    if (card && answer.trim() !== "" && !grade.isPending) grade.mutate({ id: card.id, text: answer });
  }, [card, answer, grade]);

  const swipe = useSwipe({
    swipeEnabled: revealed && !rate.isPending && leaving === null,
    onGesture: (g) => {
      if (g === "tap") return;
      const dir = g;
      setLeaving(dir);
      const r: Rating = dir === "left" ? 1 : 3;
      window.setTimeout(() => onRate(r), prefersReducedMotion() ? 0 : FLY_OUT_MS);
    },
  });

  const toggleFocus = useCallback(() => {
    setFocus((f) => {
      writeFocus(!f);
      return !f;
    });
  }, []);

  useEffect(() => {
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

  const setMode = (m: ReviewMode) => {
    const nextParams = new URLSearchParams(params);
    if (m === "all") nextParams.delete("mode");
    else nextParams.set("mode", m);
    resetCard();
    setParams(nextParams);
  };

  const remaining = next.data ? next.data.remaining.new + next.data.remaining.learning + next.data.remaining.review : 0;
  const reviewedToday = typeof stats.data?.reviewed_today === "number" ? stats.data.reviewed_today : done;
  const totalToday = reviewedToday + remaining;
  const progressPct = totalToday > 0 ? Math.min(100, Math.round((reviewedToday / totalToday) * 100)) : 100;

  const top = (
    <div className="review-top-wrap">
      <div className="review-top">
        <div className="mode-switch" role="group" aria-label={t("review.modeAria")}>
          {MODES.map((m) => (
            <button key={m.mode} type="button" title={t(m.hint)} aria-pressed={mode === m.mode} onClick={() => setMode(m.mode)}>
              {t(m.label)}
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
            className="focus-toggle btn-secondary btn-sm"
            aria-pressed={focus}
            title={focus ? t("review.exitFocusHint") : t("review.focusHint")}
            onClick={toggleFocus}
          >
            {focus ? t("review.exitFocus") : t("review.focus")}
          </button>
        </div>
      </div>

      {totalToday > 0 && (
        <div className="review-progress">
          <div className="review-progress-bar">
            <div className="review-progress-fill" style={{ width: `${progressPct}%` }} />
          </div>
          <span className="muted small review-progress-text">
            {reviewedToday} / {totalToday} {t("dash.today").toLowerCase()}
          </span>
        </div>
      )}
    </div>
  );

  if (next.isPending || next.isError) {
    return (
      <section className="review review-shell">
        {top}
        <div className="review-scroll">
          {next.isPending ? <Loading what={t("review.loading")} /> : <ErrorBox error={next.error} />}
        </div>
      </section>
    );
  }

  if (!card) {
    return (
      <section className="review review-shell review-done">
        {top}
        <div className="review-scroll">
          <div className="review-done-card">
            <h1>{done > 0 ? t("review.allDoneCount", { n: done }) : t("review.allDone")}</h1>
            {done > 0 && (
              <SessionSummary tally={tally} elapsedMs={Date.now() - (startedAt.current ?? Date.now())} mode={mode} onMode={setMode} />
            )}
            {next.data.next_due_at ? (
              <p className="muted">{t("review.learningDue", { ivl: formatInterval(next.data.next_due_at, new Date(), t) })}</p>
            ) : mode === "deep" ? (
              <p className="muted">{t("review.noChallenges")}</p>
            ) : (
              <p className="muted">{t("review.nothingDue")}</p>
            )}
            <div className="row">
              <button type="button" className="primary" onClick={() => void next.refetch()}>
                {t("review.checkAgain")}
              </button>
              {done === 0 && (
                <Link className="button btn-secondary" to="/">
                  {t("review.backToDashboard")}
                </Link>
              )}
            </div>
          </div>
        </div>
      </section>
    );
  }

  const deckName = decks.data?.find((d) => d.id === card.deck_id)?.name;
  const dragHint = Math.min(1, Math.abs(swipe.dx) / SWIPE_DISTANCE);

  const handleStageClick = (e: React.MouseEvent<HTMLDivElement>) => {
    if (!tapReveals || revealed) return;
    const selection = typeof window !== "undefined" ? window.getSelection()?.toString() : "";
    if (selection) return;
    if (e.target instanceof Element && e.target.closest("button, a, input, textarea, select, label")) return;
    setRevealed(true);
  };

  return (
    <section className={`review review-shell${revealed ? " is-revealed" : ""}${isChallenge && !revealed ? " is-challenge-writing" : ""}`}>
      {top}

      <div
        className={`review-scroll${tapReveals && !revealed ? " is-tappable-stage" : ""}`}
        onClick={handleStageClick}
      >
        <div
          key={card.id}
          className={`card-stage${tapReveals && !revealed ? " tappable" : ""}${leaving ? ` leaving-${leaving}` : ""}${swipe.dx !== 0 ? " dragging" : ""}`}
          style={swipe.dx !== 0 ? { transform: `translateX(${swipe.dx}px) rotate(${swipe.dx / 25}deg)` } : undefined}
          {...swipe.handlers}
        >
          {swipe.dx !== 0 && (
            <span className={`swipe-label ${swipe.dx < 0 ? "again" : "good"}`} style={{ opacity: dragHint }} aria-hidden>
              {swipe.dx < 0 ? t("rating.1") : t("rating.3")}
            </span>
          )}
          <CardFace
            card={card}
            front={next.data.front}
            revealed={revealed}
            tapHint={tapReveals ? t("review.tapHint") : undefined}
            onPick={() => setRevealed(true)}
            meta={{ deckName }}
          />
        </div>

        {isChallenge && (
          <div className="panel-card challenge-answer">
            <div className="challenge-answer-head">
              <label htmlFor="challenge-textarea" className="zone-label">
                {t("review.yourAnswer")}
              </label>
              {(card.data.rubric?.length ?? 0) > 0 && (
                <span className="muted small">Graded against {card.data.rubric!.length} key points by LLM</span>
              )}
            </div>
            <textarea
              id="challenge-textarea"
              value={answer}
              onChange={(e) => setAnswer(e.target.value)}
              rows={6}
              maxLength={4000}
              disabled={revealed || grade.isPending}
              placeholder={t("review.answerPlaceholder")}
            />
            {!revealed && (
              <div className="challenge-answer-foot">
                <button
                  type="button"
                  className="btn-secondary"
                  disabled={grade.isPending}
                  onClick={() => {
                    setGraded("skipped");
                    setRevealed(true);
                  }}
                >
                  {t("review.dontKnow")}
                </button>
                <button type="button" className="primary" disabled={answer.trim() === "" || grade.isPending} onClick={submitAnswer}>
                  {grade.isPending ? t("review.grading") : t("review.check")} <kbd>Ctrl+Enter</kbd>
                </button>
              </div>
            )}
            <ErrorBox error={grade.error} />
          </div>
        )}

        {graded && graded !== "skipped" && <GradePanel grade={graded} />}
        <ErrorBox error={rate.error} />
        {card.status === "stale" && <p className="muted small">{t("review.stale")}</p>}
      </div>

      {(revealed || tapReveals) && (
        <div className={`rating-dock${!revealed ? " is-mobile-only" : ""}`}>
          {!revealed ? (
            tapReveals && (
              <button type="button" className="primary reveal mobile-reveal-only" onClick={() => setRevealed(true)}>
                {t("review.show")}
              </button>
            )
          ) : (
            <>
              {suggested && <p className="muted small suggested-hint">{t("review.suggestedHint")}</p>}
              <p className="swipe-hint">{t("review.swipeHint")}</p>
              <div className="ratings">
                {RATINGS.map(({ r, cls, sub }) => (
                  <button
                    key={r}
                    type="button"
                    className={`rate ${cls}${suggested === r ? " suggested" : ""}${rate.isPending && rate.variables?.r === r ? " pending" : ""}`}
                    disabled={rate.isPending}
                    onClick={() => onRate(r)}
                  >
                    <span className="rate-left">
                      <kbd>{r}</kbd>
                      <span className="rate-text">
                        <span className="rate-title">
                          {t(`rating.${r}`)}
                          {suggested === r && <span className="rate-suggested">{t("review.suggested")}</span>}
                        </span>
                        <span className="rate-sub">{sub}</span>
                      </span>
                    </span>
                    <span className="rate-ivl">
                      {next.data.intervals[r] ? formatInterval(next.data.intervals[r]!, new Date(), t) : ""}
                    </span>
                  </button>
                ))}
              </div>
            </>
          )}
        </div>
      )}
    </section>
  );
}

/** Shows the grader's verdict per key point, misconceptions and feedback. */
function GradePanel({ grade }: { grade: Grade }) {
  const { t, locale } = useT();
  const covered = grade.points.filter((p) => p.verdict === "covered").length;
  return (
    <div className="grade-panel" aria-label={t("review.gradeAria")}>
      <p className="grade-summary">
        <strong>{t("review.covered", { covered, total: grade.points.length })}</strong>{" "}
        {grade.feedback}
      </p>
      <ul className="grade-points">
        {grade.points.map((p, i) => (
          <li key={i}>
            <Badge kind={p.verdict}>{t(`verdict.${p.verdict}`)}</Badge>
            <span>
              <span className="grade-point">{p.point}</span>
              {p.comment && <span className="muted small"> — {p.comment}</span>}
            </span>
          </li>
        ))}
      </ul>
      {grade.misconceptions.length > 0 && (
        <div className="grade-misconceptions">
          <strong>{t("review.incorrect")}</strong>
          <ul>
            {grade.misconceptions.map((m, i) => (
              <li key={i}>{m}</li>
            ))}
          </ul>
        </div>
      )}
      <p className="muted small">
        {t("common.tokens", { n: (grade.usage.input_tokens + grade.usage.output_tokens).toLocaleString(locale) })}
      </p>
    </div>
  );
}

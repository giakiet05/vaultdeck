import { Link } from "react-router";
import type { Rating, ReviewMode } from "../types";

/**
 * Circular progress of today's queue.
 *
 * @param done cards reviewed today.
 * @param left cards still in today's queue.
 * @param size rendered width/height in px (large rings get a bigger label).
 */
export function TodayRing({ done, left, size = 40 }: { done: number; left: number; size?: number }) {
  const total = done + left;
  const pct = total === 0 ? 1 : done / total;
  const r = 15;
  const c = 2 * Math.PI * r;
  return (
    <div className={`today-ring${size > 60 ? " today-ring-lg" : ""}`} role="img" aria-label={`Today: ${done} of ${total} reviewed`} title={`Today: ${done} of ${total} reviewed`}>
      <svg viewBox="0 0 36 36" width={size} height={size} aria-hidden>
        <circle className="ring-track" cx="18" cy="18" r={r} />
        <circle
          className="ring-fill"
          cx="18"
          cy="18"
          r={r}
          strokeDasharray={c}
          strokeDashoffset={c * (1 - pct)}
          transform="rotate(-90 18 18)"
        />
      </svg>
      <span className="ring-label">
        <strong>{done}</strong>
        <span>/{total}</span>
      </span>
    </div>
  );
}

/**
 * Remaining-today counters with labels.
 *
 * @param rem cards left per queue.
 */
export function QueueCounts({ rem }: { rem: { new: number; learning: number; review: number } }) {
  return (
    <div className="review-counts" aria-label="remaining today">
      <span className="count count-new">
        <strong>{rem.new}</strong> new
      </span>
      <span className="count count-learning">
        <strong>{rem.learning}</strong> learning
      </span>
      <span className="count count-review">
        <strong>{rem.review}</strong> due
      </span>
    </div>
  );
}

/** Ratings given during one session, by rating value. */
export type SessionTally = Record<Rating, number>;

/** An empty tally. */
export const emptyTally = (): SessionTally => ({ 1: 0, 2: 0, 3: 0, 4: 0 });

const SEGMENTS: { r: Rating; label: string; cls: string }[] = [
  { r: 1, label: "Again", cls: "again" },
  { r: 2, label: "Hard", cls: "hard" },
  { r: 3, label: "Good", cls: "good" },
  { r: 4, label: "Easy", cls: "easy" },
];

/**
 * Formats a duration as m:ss.
 *
 * @param ms milliseconds.
 */
export function formatDuration(ms: number): string {
  const s = Math.max(0, Math.round(ms / 1000));
  return `${Math.floor(s / 60)}:${String(s % 60).padStart(2, "0")}`;
}

/**
 * End-of-session recap: count, time, recall rate and the rating mix.
 *
 * @param tally ratings given this session.
 * @param elapsedMs session duration.
 * @param mode current review mode, used to offer the other modes.
 * @param onMode switches mode.
 */
export function SessionSummary({
  tally,
  elapsedMs,
  mode,
  onMode,
}: {
  tally: SessionTally;
  elapsedMs: number;
  mode: ReviewMode;
  onMode: (m: ReviewMode) => void;
}) {
  const total = tally[1] + tally[2] + tally[3] + tally[4];
  const recalled = total === 0 ? 0 : Math.round(((total - tally[1]) / total) * 100);
  return (
    <div className="session-summary" aria-label="session summary">
      <div className="summary-stats">
        <div>
          <strong>{total}</strong>
          <span>cards</span>
        </div>
        <div>
          <strong>{formatDuration(elapsedMs)}</strong>
          <span>time</span>
        </div>
        <div>
          <strong>{recalled}%</strong>
          <span>recalled</span>
        </div>
      </div>
      <div className="summary-bar" aria-hidden>
        {SEGMENTS.filter((s) => tally[s.r] > 0).map((s) => (
          <span key={s.r} className={`seg ${s.cls}`} style={{ flexGrow: tally[s.r] }} />
        ))}
      </div>
      <ul className="summary-legend">
        {SEGMENTS.map((s) => (
          <li key={s.r} className={s.cls}>
            {s.label} <strong>{tally[s.r]}</strong>
          </li>
        ))}
      </ul>
      <div className="row wrap summary-actions">
        {mode !== "deep" && (
          <button type="button" onClick={() => onMode("deep")}>
            Continue with Deep
          </button>
        )}
        {mode !== "quick" && (
          <button type="button" onClick={() => onMode("quick")}>
            Continue with Quick
          </button>
        )}
        <Link className="button" to="/">
          Dashboard
        </Link>
      </div>
    </div>
  );
}

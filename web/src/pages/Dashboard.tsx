import { Link } from "react-router";
import { useQuery } from "@tanstack/react-query";
import { api } from "../api";
import { Badge, ErrorBox, Loading, Stat } from "../components/ui";
import { TodayRing } from "../components/ReviewWidgets";
import { ColumnChart, Donut, Heatmap, RetentionChart, longDay, parseDay, shortDay } from "../components/Charts";
import type { Column } from "../components/Charts";
import type { Deck, Stats } from "../types";

/** Formats a 0-1 ratio as a whole percentage. */
const pct = (v: number) => `${Math.round(v * 100)}%`;

/** Home page: today's goal, activity, progress charts, decks and the workload forecast. */
export function DashboardPage() {
  const stats = useQuery({ queryKey: ["stats"], queryFn: () => api.stats() });
  const decks = useQuery({ queryKey: ["decks"], queryFn: api.decks });

  if (stats.isPending || decks.isPending) return <Loading />;
  if (stats.isError) return <ErrorBox error={stats.error} />;
  if (decks.isError) return <ErrorBox error={decks.error} />;

  const s = stats.data;
  return (
    <section className="dashboard">
      <TodayGoal s={s} />

      <div className="stats-row">
        <Stat
          label="in memory"
          value={s.memory_bank}
          hint="Cards you would likely recall if asked right now (FSRS estimate across all reviewed cards)"
        />
        <Stat label="day streak" value={s.streak_days} hint={`Best streak in the last year: ${s.best_streak} days`} />
        <Stat label="best streak" value={s.best_streak} hint="Longest run of review days in the last year" />
        <Stat
          label="retention (30d)"
          value={s.retention_30d === null ? "–" : pct(s.retention_30d)}
          hint={`Share of mature reviews answered Hard, Good or Easy; your target is ${pct(s.target_retention)}`}
        />
        <Stat label="due now" value={s.due_now} />
        <Stat label="new available" value={s.new_available} />
      </div>

      {s.drafts > 0 && (
        <p className="notice">
          {s.drafts} generated card{s.drafts === 1 ? "" : "s"} waiting for approval — open a deck to review drafts.
        </p>
      )}

      <div className="chart-panel">
        <div className="panel-head">
          <h2>Activity</h2>
          <span className="muted">
            {s.history.length} review day{s.history.length === 1 ? "" : "s"} in the last year
          </span>
        </div>
        <Heatmap history={s.history} today={s.today} />
      </div>

      <h2>Decks</h2>
      <DeckList decks={decks.data} />

      <div className="dash-grid">
        <MaturityPanel s={s} />
        <RetentionPanel s={s} />
        <RatingsPanel s={s} />
        <ForecastPanel s={s} />
      </div>
    </section>
  );
}

/**
 * Today's goal: progress ring, what is left and the streak nudge.
 *
 * @param s stats.
 */
function TodayGoal({ s }: { s: Stats }) {
  const r = s.remaining_today;
  const left = r.new + r.learning + r.review;
  const done = s.reviewed_today;
  let headline: string;
  if (left > 0) headline = `${left} card${left === 1 ? "" : "s"} left today`;
  else if (done > 0) headline = "All done for today";
  else headline = "Nothing due today";

  let nudge: string;
  if (s.streak_days === 0) nudge = left > 0 ? "Review today to start a streak." : "Add cards to a deck to get going.";
  else if (done === 0) nudge = `Review today to keep your ${s.streak_days}-day streak.`;
  else nudge = `${s.streak_days}-day streak. Nice work.`;

  return (
    <div className="hero goal">
      <div className="goal-main">
        <TodayRing done={done} left={left} size={84} />
        <div className="goal-text">
          <strong>{headline}</strong>
          <span className="muted">
            {done} reviewed · {r.new} new · {r.learning} learning · {r.review} due
          </span>
          <span className="goal-nudge">{nudge}</span>
        </div>
      </div>
      <Link className="button primary big" to="/review">
        {left > 0 ? "Start review" : "Open review"}
      </Link>
    </div>
  );
}

/**
 * Deck list with due badges and a mastery bar.
 *
 * @param decks all decks.
 */
function DeckList({ decks }: { decks: Deck[] }) {
  if (decks.length === 0) {
    return (
      <p className="muted">
        No decks yet. In Obsidian, right-click a note or folder and choose <em>Add to ofs deck…</em>, or{" "}
        <Link to="/decks">create one here</Link>.
      </p>
    );
  }
  return (
    <ul className="deck-list">
      {decks.map((d) => {
        const reviewable = d.counts.active + d.counts.stale;
        const mastered = reviewable === 0 ? 0 : d.counts.mature / reviewable;
        return (
          <li key={d.id}>
            <div className="deck-main">
              <Link to={`/decks/${d.id}`} className="deck-name">
                {d.name}
              </Link>
              {reviewable > 0 && (
                <span className="mastery" title={`${d.counts.mature} of ${reviewable} cards mature (interval of 21+ days)`}>
                  <span className="mastery-bar">
                    <span style={{ width: pct(mastered) }} />
                  </span>
                  {pct(mastered)} mastered
                </span>
              )}
            </div>
            <span className="deck-meta">
              {d.counts.due_now > 0 && <Badge kind="due">{d.counts.due_now} due</Badge>}
              {d.counts.new > 0 && <Badge kind="new">{d.counts.new} new</Badge>}
              {d.counts.drafts > 0 && <Badge kind="draft">{d.counts.drafts} drafts</Badge>}
              {d.needs_sync && <Badge kind="sync">needs sync</Badge>}
            </span>
            <Link to={`/review?deck=${d.id}`} className="button small">
              Review
            </Link>
          </li>
        );
      })}
    </ul>
  );
}

/** Card maturity donut. */
function MaturityPanel({ s }: { s: Stats }) {
  const m = s.maturity;
  const total = m.new + m.learning + m.young + m.mature;
  return (
    <div className="chart-panel">
      <div className="panel-head">
        <h2>Card maturity</h2>
        {m.matured_week > 0 && <span className="good-text">+{m.matured_week} matured this week</span>}
      </div>
      {total === 0 ? (
        <p className="muted">No active cards yet.</p>
      ) : (
        <Donut
          center={pct(m.mature / total)}
          caption="mature"
          segments={[
            { label: "New", value: m.new, cls: "c-new" },
            { label: "Learning", value: m.learning, cls: "c-learning" },
            { label: "Young", value: m.young, cls: "c-young" },
            { label: "Mature", value: m.mature, cls: "c-mature" },
          ]}
        />
      )}
      <p className="panel-note">Mature cards come back after 21 days or more.</p>
    </div>
  );
}

/** Weekly retention against the target. */
function RetentionPanel({ s }: { s: Stats }) {
  return (
    <div className="chart-panel">
      <div className="panel-head">
        <h2>Retention</h2>
        {s.retention_30d !== null && <span className="muted">{pct(s.retention_30d)} last 30 days</span>}
      </div>
      {s.retention_weekly.length === 0 ? (
        <p className="muted">Appears once cards you already learned come back for review.</p>
      ) : (
        <RetentionChart weeks={s.retention_weekly} target={s.target_retention} />
      )}
      <p className="panel-note">Share of mature reviews you recalled, per week.</p>
    </div>
  );
}

/** Ratings per day over the last 30 days. */
function RatingsPanel({ s }: { s: Stats }) {
  const days = s.ratings_by_day;
  const total = days.reduce((a, d) => a + d.again + d.hard + d.good + d.easy, 0);
  const last = days.length - 1;
  const columns: Column[] = days.map((d, i) => {
    const n = d.again + d.hard + d.good + d.easy;
    // Label every 7th day counting back from today so labels never collide with "Today".
    let label = "";
    if (i === last) label = "Today";
    else if ((last - i) % 7 === 0) label = shortDay(d.date);
    return {
      key: d.date,
      label,
      title: `${longDay(d.date)}: ${n} reviews (Again ${d.again}, Hard ${d.hard}, Good ${d.good}, Easy ${d.easy})`,
      parts: [
        { value: d.again, cls: "again" },
        { value: d.hard, cls: "hard" },
        { value: d.good, cls: "good" },
        { value: d.easy, cls: "easy" },
      ],
    };
  });
  return (
    <div className="chart-panel">
      <div className="panel-head">
        <h2>Last 30 days</h2>
        <span className="muted">
          {total} review{total === 1 ? "" : "s"} · {Math.round((total / Math.max(1, days.length)) * 10) / 10}/day
        </span>
      </div>
      {total === 0 ? (
        <p className="muted">No reviews in the last 30 days.</p>
      ) : (
        <>
          <ColumnChart columns={columns} ariaLabel="Reviews per day for the last 30 days, by rating" />
          <ul className="chart-legend inline">
            <li>
              <span className="swatch again" />
              Again
            </li>
            <li>
              <span className="swatch hard" />
              Hard
            </li>
            <li>
              <span className="swatch good" />
              Good
            </li>
            <li>
              <span className="swatch easy" />
              Easy
            </li>
          </ul>
        </>
      )}
    </div>
  );
}

/**
 * Finds a day that is much busier than the 14-day average.
 *
 * @param days forecast days.
 * @returns the heavy day, or null when the load is even.
 */
export function heavyDay(days: { date: string; count: number }[]): { date: string; count: number } | null {
  if (days.length === 0) return null;
  const mean = days.reduce((a, d) => a + d.count, 0) / days.length;
  const peak = days.reduce((a, d) => (d.count > a.count ? d : a), days[0]!);
  return peak.count >= 10 && peak.count >= 2 * mean ? peak : null;
}

/** Reviews due per day for the next 14 days. */
function ForecastPanel({ s }: { s: Stats }) {
  const days = s.forecast;
  const total = days.reduce((a, d) => a + d.count, 0);
  const heavy = heavyDay(days);
  const columns: Column[] = days.map((d, i) => ({
    key: d.date,
    label: i === 0 ? "Today" : i % 2 === 0 ? String(parseDay(d.date).getUTCDate()) : "",
    title: `${longDay(d.date)}: ${d.count} review${d.count === 1 ? "" : "s"} due`,
    parts: [{ value: d.count, cls: "accent" }],
    highlight: i === 0,
  }));
  return (
    <div className="chart-panel">
      <div className="panel-head">
        <h2>Next 14 days</h2>
        <span className="muted">{total} reviews due</span>
      </div>
      {total === 0 ? (
        <p className="muted">Nothing scheduled yet.</p>
      ) : (
        <ColumnChart columns={columns} ariaLabel="Reviews due per day for the next 14 days" showValues />
      )}
      {heavy && (
        <p className="panel-note warn-text">
          Busiest day: {longDay(heavy.date)} with {heavy.count} reviews. Reviewing every day keeps the load even.
        </p>
      )}
    </div>
  );
}

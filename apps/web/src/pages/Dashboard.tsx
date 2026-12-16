import { Link } from "react-router";
import { useQuery } from "@tanstack/react-query";
import { api } from "../api";
import { Badge, ErrorBox, Loading, Stat } from "../components/ui";
import { TodayRing } from "../components/ReviewWidgets";
import { ColumnChart, Donut, Heatmap, RetentionChart, longDay, parseDay, shortDay } from "../components/Charts";
import type { Column } from "../components/Charts";
import { useT } from "../i18n";
import type { Deck, Stats } from "../types";

/** Formats a 0-1 ratio as a whole percentage. */
const pct = (v: number) => `${Math.round(v * 100)}%`;

/** Home page: today's goal, KPIs, activity heatmap, deck cards grid and progress charts. */
export function DashboardPage() {
  const { t } = useT();
  const stats = useQuery({ queryKey: ["stats"], queryFn: () => api.stats() });
  const decks = useQuery({ queryKey: ["decks"], queryFn: api.decks });

  if (stats.isPending || decks.isPending) return <Loading />;
  if (stats.isError) return <ErrorBox error={stats.error} />;
  if (decks.isError) return <ErrorBox error={decks.error} />;

  const s = stats.data;
  return (
    <section className="dashboard page-stack">
      <TodayGoal s={s} />

      <div className="stats-grid">
        <Stat label={t("dash.inMemory")} value={s.memory_bank} hint={t("dash.inMemoryHint")} />
        <Stat label={t("dash.dayStreak")} value={s.streak_days} hint={t("dash.dayStreakHint", { n: s.best_streak })} />
        <Stat label={t("dash.bestStreak")} value={s.best_streak} hint={t("dash.bestStreakHint")} />
        <Stat
          label={t("dash.retention")}
          value={s.retention_30d === null ? "–" : pct(s.retention_30d)}
          hint={t("dash.retentionHint", { target: pct(s.target_retention) })}
        />
        <Stat label={t("dash.dueNow")} value={s.due_now} />
        <Stat label={t("dash.newAvailable")} value={s.new_available} />
      </div>

      {s.drafts > 0 && <p className="notice">{t("dash.draftsWaiting", { n: s.drafts })}</p>}

      <div className="chart-panel">
        <div className="panel-head">
          <h2>{t("dash.activity")}</h2>
          <span className="muted small">{t("dash.reviewDays", { n: s.history.length })}</span>
        </div>
        <Heatmap history={s.history} today={s.today} />
      </div>

      <div className="section-head">
        <h2>{t("dash.decks")}</h2>
        <Link className="small" to="/decks">
          {t("nav.decks")} →
        </Link>
      </div>
      <DeckGrid decks={decks.data} />

      <div className="dash-grid">
        <MaturityPanel s={s} />
        <RetentionPanel s={s} />
        <RatingsPanel s={s} />
        <ForecastPanel s={s} />
      </div>
    </section>
  );
}

/** Today's goal hero card: progress ring, remaining queue and primary Review CTA. */
function TodayGoal({ s }: { s: Stats }) {
  const { t } = useT();
  const r = s.remaining_today;
  const left = r.new + r.learning + r.review;
  const done = s.reviewed_today;
  let headline: string;
  if (left > 0) headline = t("dash.left", { n: left });
  else if (done > 0) headline = t("dash.allDone");
  else headline = t("dash.nothingDue");

  let nudge: string;
  if (s.streak_days === 0) nudge = left > 0 ? t("dash.startStreak") : t("dash.addCards");
  else if (done === 0) nudge = t("dash.keepStreak", { n: s.streak_days });
  else nudge = t("dash.streakNice", { n: s.streak_days });

  return (
    <div className="hero goal">
      <div className="goal-main">
        <TodayRing done={done} left={left} size={84} />
        <div className="goal-text">
          <strong>{headline}</strong>
          <span className="muted">{t("dash.split", { done, new: r.new, learning: r.learning, due: r.review })}</span>
          <span className="goal-nudge">{nudge}</span>
        </div>
      </div>
      <Link className="button primary big" to="/review">
        {left > 0 ? t("dash.startReview") : t("dash.openReview")}
      </Link>
    </div>
  );
}

/** Deck cards grid with due badges, mastery bar and Review shortcut. */
function DeckGrid({ decks }: { decks: Deck[] }) {
  const { t } = useT();
  if (decks.length === 0) {
    return (
      <p className="muted">
        {t("dash.noDecks")} <Link to="/decks">{t("dash.createOne")}</Link>.
      </p>
    );
  }
  return (
    <div className="deck-cards-grid">
      {decks.map((d) => {
        const reviewable = d.counts.active + d.counts.stale;
        const mastered = reviewable === 0 ? 0 : d.counts.mature / reviewable;
        return (
          <article key={d.id} className="deck-card">
            <div className="deck-card-head">
              <Link to={`/decks/${d.id}`} className="deck-card-title">
                {d.name}
              </Link>
              <span className="deck-card-badges">
                {d.counts.due_now > 0 && <Badge kind="due">{t("badge.due", { n: d.counts.due_now })}</Badge>}
                {d.counts.new > 0 && <Badge kind="new">{t("badge.new", { n: d.counts.new })}</Badge>}
                {d.counts.drafts > 0 && <Badge kind="draft">{t("badge.drafts", { n: d.counts.drafts })}</Badge>}
                {d.needs_sync && <Badge kind="sync">{t("badge.needsSync")}</Badge>}
                {d.is_mock && <Badge kind="mock">{t("badge.mock")}</Badge>}
              </span>
            </div>
            {d.description && <p className="deck-card-desc">{d.description}</p>}
            {reviewable > 0 && (
              <div className="mastery" title={t("dash.masteredHint", { mature: d.counts.mature, total: reviewable })}>
                <span className="mastery-bar">
                  <span style={{ width: pct(mastered) }} />
                </span>
                <span className="muted small">{t("dash.mastered", { pct: pct(mastered) })}</span>
              </div>
            )}
            <footer className="deck-card-foot">
              <span className="muted small">
                {t("common.notes", { n: d.counts.notes })} · {t("common.cards", { n: reviewable })}
              </span>
              <Link to={`/review?deck=${d.id}`} className="button btn-secondary btn-sm">
                {t("dash.review")}
              </Link>
            </footer>
          </article>
        );
      })}
    </div>
  );
}

/** Card maturity donut. */
function MaturityPanel({ s }: { s: Stats }) {
  const { t } = useT();
  const m = s.maturity;
  const total = m.new + m.learning + m.young + m.mature;
  return (
    <div className="chart-panel">
      <div className="panel-head">
        <h2>{t("dash.maturity")}</h2>
        {m.matured_week > 0 && <span className="good-text">{t("dash.maturedWeek", { n: m.matured_week })}</span>}
      </div>
      {total === 0 ? (
        <p className="muted">{t("dash.noActive")}</p>
      ) : (
        <Donut
          center={pct(m.mature / total)}
          caption={t("dash.mature")}
          segments={[
            { label: t("fsrs.0"), value: m.new, cls: "c-new" },
            { label: t("fsrs.1"), value: m.learning, cls: "c-learning" },
            { label: t("dash.young"), value: m.young, cls: "c-young" },
            { label: t("dash.matureLabel"), value: m.mature, cls: "c-mature" },
          ]}
        />
      )}
      <p className="panel-note">{t("dash.maturityNote")}</p>
    </div>
  );
}

/** Weekly retention against the target. */
function RetentionPanel({ s }: { s: Stats }) {
  const { t } = useT();
  return (
    <div className="chart-panel">
      <div className="panel-head">
        <h2>{t("dash.retentionTitle")}</h2>
        {s.retention_30d !== null && <span className="muted">{t("dash.retentionLast30", { pct: pct(s.retention_30d) })}</span>}
      </div>
      {s.retention_weekly.length === 0 ? (
        <p className="muted">{t("dash.retentionEmpty")}</p>
      ) : (
        <RetentionChart weeks={s.retention_weekly} target={s.target_retention} />
      )}
      <p className="panel-note">{t("dash.retentionNote")}</p>
    </div>
  );
}

/** Ratings per day over the last 30 days. */
function RatingsPanel({ s }: { s: Stats }) {
  const { t, lang } = useT();
  const days = s.ratings_by_day;
  const total = days.reduce((a, d) => a + d.again + d.hard + d.good + d.easy, 0);
  const last = days.length - 1;
  const columns: Column[] = days.map((d, i) => {
    const n = d.again + d.hard + d.good + d.easy;
    let label = "";
    if (i === last) label = t("dash.today");
    else if ((last - i) % 7 === 0) label = shortDay(d.date, lang);
    return {
      key: d.date,
      label,
      title: t("dash.ratingsTitle", { day: longDay(d.date, lang), n, again: d.again, hard: d.hard, good: d.good, easy: d.easy }),
      parts: [
        { value: d.again, cls: "again" },
        { value: d.hard, cls: "hard" },
        { value: d.good, cls: "good" },
        { value: d.easy, cls: "easy" },
      ],
    };
  });
  const avg = Math.round((total / Math.max(1, days.length)) * 10) / 10;
  return (
    <div className="chart-panel">
      <div className="panel-head">
        <h2>{t("dash.last30")}</h2>
        <span className="muted">{t("dash.last30Summary", { n: total, avg: avg.toLocaleString(lang) })}</span>
      </div>
      {total === 0 ? (
        <p className="muted">{t("dash.last30Empty")}</p>
      ) : (
        <>
          <ColumnChart columns={columns} ariaLabel={t("dash.last30Aria")} />
          <ul className="chart-legend inline">
            {(["again", "hard", "good", "easy"] as const).map((cls, i) => (
              <li key={cls}>
                <span className={`swatch ${cls}`} />
                {t(`rating.${(i + 1) as 1 | 2 | 3 | 4}`)}
              </li>
            ))}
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
  const { t, lang } = useT();
  const days = s.forecast;
  const total = days.reduce((a, d) => a + d.count, 0);
  const heavy = heavyDay(days);
  const columns: Column[] = days.map((d, i) => ({
    key: d.date,
    label: i === 0 ? t("dash.today") : i % 2 === 0 ? String(parseDay(d.date).getUTCDate()) : "",
    title: t("dash.forecastTitle", { day: longDay(d.date, lang), n: d.count }),
    parts: [{ value: d.count, cls: "accent" }],
    highlight: i === 0,
  }));
  return (
    <div className="chart-panel">
      <div className="panel-head">
        <h2>{t("dash.forecast")}</h2>
        <span className="muted">{t("dash.forecastDue", { n: total })}</span>
      </div>
      {total === 0 ? (
        <p className="muted">{t("dash.forecastEmpty")}</p>
      ) : (
        <ColumnChart columns={columns} ariaLabel={t("dash.forecastAria")} showValues />
      )}
      {heavy && <p className="panel-note warn-text">{t("dash.busiest", { day: longDay(heavy.date, lang), n: heavy.count })}</p>}
    </div>
  );
}

import { Link } from "react-router";
import { useQuery } from "@tanstack/react-query";
import { api } from "../api";
import { Badge, ErrorBox, Loading, Stat } from "../components/ui";
import type { DayCount } from "../types";

/** Home page: today's numbers, per-deck due counts and a forecast. */
export function DashboardPage() {
  const stats = useQuery({ queryKey: ["stats"], queryFn: () => api.stats() });
  const decks = useQuery({ queryKey: ["decks"], queryFn: api.decks });

  if (stats.isPending || decks.isPending) return <Loading />;
  if (stats.isError) return <ErrorBox error={stats.error} />;
  if (decks.isError) return <ErrorBox error={decks.error} />;

  const s = stats.data;
  const dueToday = s.due_now;
  return (
    <section>
      <div className="hero">
        <div className="stats-row">
          <Stat label="due now" value={dueToday} />
          <Stat label="new available" value={s.new_available} />
          <Stat label="reviewed today" value={s.reviewed_today} />
          <Stat label="day streak" value={s.streak_days} />
          <Stat
            label="retention (30d)"
            value={s.retention_30d === null ? "–" : `${Math.round(s.retention_30d * 100)}%`}
            hint="Share of mature reviews answered Hard, Good or Easy"
          />
        </div>
        <Link className="button primary big" to="/review">
          Start review
        </Link>
      </div>

      {s.drafts > 0 && (
        <p className="notice">
          {s.drafts} generated card{s.drafts === 1 ? "" : "s"} waiting for approval — open a deck to review drafts.
        </p>
      )}

      <h2>Decks</h2>
      {decks.data.length === 0 ? (
        <p className="muted">
          No decks yet. In Obsidian, right-click a note or folder and choose <em>Add to ofs deck…</em>, or{" "}
          <Link to="/decks">create one here</Link>.
        </p>
      ) : (
        <ul className="deck-list">
          {decks.data.map((d) => (
            <li key={d.id}>
              <Link to={`/decks/${d.id}`} className="deck-name">
                {d.name}
              </Link>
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
          ))}
        </ul>
      )}

      <h2>Next 14 days</h2>
      <Bars data={s.forecast} empty="Nothing scheduled yet." />
    </section>
  );
}

/** Minimal bar chart of counts per day. */
function Bars({ data, empty }: { data: DayCount[]; empty: string }) {
  if (data.length === 0) return <p className="muted">{empty}</p>;
  const max = Math.max(...data.map((d) => d.count), 1);
  return (
    <div className="bars" role="img" aria-label="reviews due per day">
      {data.map((d) => (
        <div key={d.date} className="bar" title={`${d.date}: ${d.count}`}>
          <span className="bar-fill" style={{ height: `${(d.count / max) * 100}%` }} />
          <span className="bar-label">{d.date.slice(5)}</span>
          <span className="bar-value">{d.count}</span>
        </div>
      ))}
    </div>
  );
}

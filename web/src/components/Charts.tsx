import { useEffect, useRef } from "react";
import { LOCALES, useT } from "../i18n";
import type { Lang } from "../i18n";
import type { DayCount, WeekRetention } from "../types";

/**
 * Parses a YYYY-MM-DD date as midnight UTC so day arithmetic ignores time zones.
 *
 * @param d date string.
 */
export function parseDay(d: string): Date {
  return new Date(`${d}T00:00:00Z`);
}

/**
 * Adds days to a UTC date.
 *
 * @param d start date.
 * @param n days to add (may be negative).
 */
export function addDays(d: Date, n: number): Date {
  return new Date(d.getTime() + n * 86_400_000);
}

/** Formats a UTC date as YYYY-MM-DD. */
export function isoDay(d: Date): string {
  return d.toISOString().slice(0, 10);
}

/**
 * Formats a UTC date with Intl in the interface language.
 *
 * @param d date (midnight UTC).
 * @param lang interface language.
 * @param opts Intl options; the time zone is always UTC.
 */
function fmt(d: Date, lang: Lang, opts: Intl.DateTimeFormatOptions): string {
  return new Intl.DateTimeFormat(LOCALES[lang], { ...opts, timeZone: "UTC" }).format(d);
}

/**
 * Compact month label for the heatmap. Vietnamese Intl gives "Tháng 12", too wide for
 * one heatmap column group, so it uses the common short form "thg 12" instead.
 *
 * @param d any date in the month (UTC).
 * @param lang interface language.
 */
export function monthLabel(d: Date, lang: Lang): string {
  return lang === "vi" ? `thg ${d.getUTCMonth() + 1}` : fmt(d, lang, { month: "short" });
}

/** Short "Nov 14" (vi: "14 thg 11") label of a YYYY-MM-DD date. */
export function shortDay(d: string, lang: Lang = "en"): string {
  return fmt(parseDay(d), lang, { month: "short", day: "numeric" });
}

/** "Sat, Nov 14" (vi: "Th 7, 14 thg 11") label of a YYYY-MM-DD date. */
export function longDay(d: string, lang: Lang = "en"): string {
  return fmt(parseDay(d), lang, { weekday: "short", month: "short", day: "numeric" });
}

/**
 * Intensity bucket (0-4) of a day's review count relative to the busiest day.
 *
 * @param count reviews that day.
 * @param max reviews on the busiest day.
 */
export function heatLevel(count: number, max: number): number {
  if (count <= 0 || max <= 0) return 0;
  return Math.min(4, Math.max(1, Math.ceil((count / max) * 4)));
}

const HEAT_WEEKS = 53;
const CELL = 11;
const STEP = 13;
const HEAT_LEFT = 28;
const HEAT_TOP = 14;

/**
 * GitHub-style calendar of review activity for the last year, weeks starting Monday.
 * Scrolls horizontally on narrow screens, starting at the most recent weeks.
 *
 * @param history days with at least one review.
 * @param today current review day (YYYY-MM-DD).
 */
export function Heatmap({ history, today }: { history: DayCount[]; today: string }) {
  const { t, lang } = useT();
  const scroller = useRef<HTMLDivElement>(null);
  useEffect(() => {
    const el = scroller.current;
    if (el) el.scrollLeft = el.scrollWidth;
  }, []);

  const counts = new Map(history.map((h) => [h.date, h.count]));
  const max = Math.max(0, ...history.map((h) => h.count));
  const end = parseDay(today);
  const weekday = (end.getUTCDay() + 6) % 7; // 0 = Monday
  const start = addDays(end, -weekday - (HEAT_WEEKS - 1) * 7);

  const cells = [];
  const months = [];
  let lastMonth = -1;
  for (let w = 0; w < HEAT_WEEKS; w++) {
    const monday = addDays(start, w * 7);
    if (monday.getUTCMonth() !== lastMonth) {
      // Skip a label on the first column when its month is mostly outside the grid.
      if (w > 0 || monday.getUTCDate() <= 7) {
        months.push(
          <text key={`m${w}`} x={HEAT_LEFT + w * STEP} y={10} className="heat-text">
            {monthLabel(monday, lang)}
          </text>,
        );
      }
      lastMonth = monday.getUTCMonth();
    }
    for (let d = 0; d < 7; d++) {
      const date = addDays(monday, d);
      if (date > end) break;
      const key = isoDay(date);
      const n = counts.get(key) ?? 0;
      cells.push(
        <rect
          key={key}
          x={HEAT_LEFT + w * STEP}
          y={HEAT_TOP + d * STEP}
          width={CELL}
          height={CELL}
          rx={2}
          className={`heat-cell heat-${heatLevel(n, max)}${key === today ? " heat-today" : ""}`}
        >
          <title>{t("chart.heatTitle", { day: longDay(key, lang), n })}</title>
        </rect>,
      );
    }
  }
  const width = HEAT_LEFT + HEAT_WEEKS * STEP;
  const height = HEAT_TOP + 7 * STEP;
  const activeDays = history.filter((h) => h.count > 0).length;

  return (
    <div className="heatmap">
      <div className="heatmap-scroll" ref={scroller}>
        <svg
          viewBox={`0 0 ${width} ${height}`}
          className="heatmap-svg"
          role="img"
          aria-label={t("chart.activityAria", { n: activeDays })}
        >
          {months}
          {[t("chart.mon"), t("chart.wed"), t("chart.fri")].map((l, i) => (
            <text key={i} x={0} y={HEAT_TOP + (i * 2 + 1) * STEP - 2} className="heat-text">
              {l}
            </text>
          ))}
          {cells}
        </svg>
      </div>
      <div className="heat-legend" aria-hidden>
        <span>{t("chart.less")}</span>
        {[0, 1, 2, 3, 4].map((l) => (
          <span key={l} className={`heat-swatch heat-${l}`} />
        ))}
        <span>{t("chart.more")}</span>
      </div>
    </div>
  );
}

/** One slice of a donut chart. */
export interface DonutSegment {
  label: string;
  value: number;
  /** CSS class setting the slice color. */
  cls: string;
}

/**
 * Donut chart with a legend and a number in the middle.
 *
 * @param segments slices in drawing order.
 * @param center big number shown in the middle.
 * @param caption small text under the number.
 */
export function Donut({ segments, center, caption }: { segments: DonutSegment[]; center: string; caption: string }) {
  const total = segments.reduce((a, s) => a + s.value, 0);
  // r makes the circumference 100, so dash lengths are percentages.
  const r = 15.9155;
  let offset = 25;
  return (
    <div className="donut">
      <svg viewBox="0 0 42 42" className="donut-svg" role="img" aria-label={segments.map((s) => `${s.label} ${s.value}`).join(", ")}>
        <circle cx="21" cy="21" r={r} className="donut-track" />
        {total > 0 &&
          segments
            .filter((s) => s.value > 0)
            .map((s) => {
              const pct = (s.value / total) * 100;
              const el = (
                <circle
                  key={s.label}
                  cx="21"
                  cy="21"
                  r={r}
                  className={`donut-seg ${s.cls}`}
                  strokeDasharray={`${pct} ${100 - pct}`}
                  strokeDashoffset={offset}
                >
                  <title>{`${s.label}: ${s.value}`}</title>
                </circle>
              );
              offset -= pct;
              return el;
            })}
        <text x="21" y="21" className="donut-center">
          {center}
        </text>
        <text x="21" y="27" className="donut-caption">
          {caption}
        </text>
      </svg>
      <ul className="chart-legend">
        {segments.map((s) => (
          <li key={s.label}>
            <span className={`swatch ${s.cls}`} />
            {s.label} <strong>{s.value}</strong>
          </li>
        ))}
      </ul>
    </div>
  );
}

/** One stacked part of a column. */
export interface ColumnPart {
  value: number;
  /** CSS class setting the part color. */
  cls: string;
}

/** One column of a ColumnChart. */
export interface Column {
  key: string;
  /** Axis label under the column ("" for none). */
  label: string;
  /** Tooltip. */
  title: string;
  /** Stacked parts, bottom first. */
  parts: ColumnPart[];
  highlight?: boolean;
}

/**
 * Responsive stacked column chart drawn with CSS, with a max gridline and axis labels.
 *
 * @param columns columns left to right.
 * @param ariaLabel accessible description.
 * @param showValues print each column's total above it.
 */
export function ColumnChart({ columns, ariaLabel, showValues = false }: { columns: Column[]; ariaLabel: string; showValues?: boolean }) {
  const totals = columns.map((c) => c.parts.reduce((a, p) => a + p.value, 0));
  const max = Math.max(1, ...totals);
  return (
    <div className="colchart" role="img" aria-label={ariaLabel}>
      <div className="colchart-plot">
        <span className="colchart-max">{max}</span>
        {columns.map((c, i) => (
          <div key={c.key} className={`col${c.highlight ? " col-highlight" : ""}`} title={c.title}>
            {showValues && totals[i]! > 0 && <span className="col-value">{totals[i]}</span>}
            <div className="col-stack" style={{ height: `${(totals[i]! / max) * 100}%` }}>
              {c.parts
                .filter((p) => p.value > 0)
                .map((p) => (
                  <span key={p.cls} className={`seg ${p.cls}`} style={{ flexGrow: p.value }} />
                ))}
            </div>
          </div>
        ))}
      </div>
      <div className="colchart-axis" aria-hidden>
        {columns.map((c) => (
          <span key={c.key}>{c.label}</span>
        ))}
      </div>
    </div>
  );
}

/**
 * Weekly retention line with a dashed target line.
 *
 * @param weeks weeks with mature reviews, oldest first.
 * @param target desired retention (0-1).
 */
export function RetentionChart({ weeks, target }: { weeks: WeekRetention[]; target: number }) {
  const { t, lang } = useT();
  const W = 320;
  const H = 140;
  const pad = { l: 34, r: 10, t: 10, b: 22 };
  const lowest = Math.min(target, ...weeks.map((w) => w.rate));
  const lo = Math.min(0.5, Math.floor(lowest * 10) / 10);
  const y = (v: number) => pad.t + (1 - (v - lo) / (1 - lo)) * (H - pad.t - pad.b);
  const x = (i: number) =>
    weeks.length === 1 ? (pad.l + W - pad.r) / 2 : pad.l + (i / (weeks.length - 1)) * (W - pad.l - pad.r);
  const ticks = [lo, (lo + 1) / 2, 1];
  const pct = (v: number) => `${Math.round(v * 100)}%`;

  return (
    <svg viewBox={`0 0 ${W} ${H}`} className="line-svg" role="img" aria-label={t("chart.retentionAria", { target: pct(target) })}>
      {ticks.map((t) => (
        <g key={t}>
          <line x1={pad.l} x2={W - pad.r} y1={y(t)} y2={y(t)} className="grid-line" />
          <text x={pad.l - 6} y={y(t) + 3} className="axis-text" textAnchor="end">
            {pct(t)}
          </text>
        </g>
      ))}
      <line x1={pad.l} x2={W - pad.r} y1={y(target)} y2={y(target)} className="target-line" />
      <text x={W - pad.r} y={y(target) - 4} className="axis-text target-text" textAnchor="end">
        {t("chart.target", { target: pct(target) })}
      </text>
      {weeks.length > 1 && <polyline points={weeks.map((w, i) => `${x(i)},${y(w.rate)}`).join(" ")} className="line-path" />}
      {weeks.map((w, i) => (
        <circle key={w.week} cx={x(i)} cy={y(w.rate)} r={3.5} className={`line-dot${w.rate < target ? " below" : ""}`}>
          <title>{t("chart.weekTitle", { week: shortDay(w.week, lang), pct: pct(w.rate), n: w.reviews })}</title>
        </circle>
      ))}
      {weeks.length > 0 && (
        <>
          <text x={x(0)} y={H - 6} className="axis-text" textAnchor={weeks.length === 1 ? "middle" : "start"}>
            {shortDay(weeks[0]!.week, lang)}
          </text>
          {weeks.length > 1 && (
            <text x={x(weeks.length - 1)} y={H - 6} className="axis-text" textAnchor="end">
              {shortDay(weeks[weeks.length - 1]!.week, lang)}
            </text>
          )}
        </>
      )}
    </svg>
  );
}

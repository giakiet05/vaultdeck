import { translate } from "../i18n";
import type { TFn } from "../i18n";

/** English translator used when callers do not pass one. */
const enT: TFn = (key, vars) => translate("en", key, vars);

/**
 * Formats the gap between now and a future instant compactly ("<1m", "10m", "3h", "4d", "2mo", "1.2y").
 *
 * @param target ISO timestamp or Date.
 * @param now reference time (defaults to the current time).
 * @param t translator for the unit labels (English by default).
 */
export function formatInterval(target: string | Date, now: Date = new Date(), t: TFn = enT): string {
  const ms = new Date(target).getTime() - now.getTime();
  const min = ms / 60_000;
  if (min < 1) return t("ivl.lt1m");
  if (min < 60) return t("ivl.m", { n: Math.round(min) });
  const h = min / 60;
  if (h < 24) return t("ivl.h", { n: Math.round(h) });
  const d = h / 24;
  if (d < 30) return t("ivl.d", { n: Math.round(d) });
  if (d < 365) return t("ivl.mo", { n: Math.round(d / 30) });
  return t("ivl.y", { n: (d / 365).toFixed(1) });
}

/**
 * Formats a past instant relative to now ("just now", "5 min ago", "3 h ago", "2 days ago", or a date).
 *
 * @param iso ISO timestamp.
 * @param now reference time.
 * @param t translator (English by default).
 * @param locale locale of the absolute date shown for old instants.
 */
export function timeAgo(iso: string | null | undefined, now: Date = new Date(), t: TFn = enT, locale?: string): string {
  if (!iso) return t("time.never");
  const ms = now.getTime() - new Date(iso).getTime();
  const min = Math.floor(ms / 60_000);
  if (min < 1) return t("time.justNow");
  if (min < 60) return t("time.minAgo", { n: min });
  const h = Math.floor(min / 60);
  if (h < 24) return t("time.hAgo", { n: h });
  const d = Math.floor(h / 24);
  if (d < 30) return t("time.daysAgo", { n: d });
  return new Date(iso).toLocaleDateString(locale);
}

/** Splits cloze text into plain parts and hidden parts. */
export interface ClozePart {
  text: string;
  hidden: boolean;
}

/**
 * Parses "Go has {{goroutines}}" into parts; hidden parts are the deletions.
 *
 * @param text cloze front.
 */
export function parseCloze(text: string): ClozePart[] {
  const parts: ClozePart[] = [];
  const re = /\{\{([^{}]+)\}\}/g;
  let last = 0;
  for (let m = re.exec(text); m !== null; m = re.exec(text)) {
    if (m.index > last) parts.push({ text: text.slice(last, m.index), hidden: false });
    parts.push({ text: m[1]!, hidden: true });
    last = m.index + m[0].length;
  }
  if (last < text.length) parts.push({ text: text.slice(last), hidden: false });
  return parts;
}

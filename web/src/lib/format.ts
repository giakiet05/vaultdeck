/**
 * Formats the gap between now and a future instant compactly ("<1m", "10m", "3h", "4d", "2mo", "1.2y").
 *
 * @param target ISO timestamp or Date.
 * @param now reference time (defaults to the current time).
 */
export function formatInterval(target: string | Date, now: Date = new Date()): string {
  const ms = new Date(target).getTime() - now.getTime();
  const min = ms / 60_000;
  if (min < 1) return "<1m";
  if (min < 60) return `${Math.round(min)}m`;
  const h = min / 60;
  if (h < 24) return `${Math.round(h)}h`;
  const d = h / 24;
  if (d < 30) return `${Math.round(d)}d`;
  if (d < 365) return `${Math.round(d / 30)}mo`;
  return `${(d / 365).toFixed(1)}y`;
}

/**
 * Formats a past instant relative to now ("just now", "5 min ago", "3 h ago", "2 days ago", or a date).
 *
 * @param iso ISO timestamp.
 * @param now reference time.
 */
export function timeAgo(iso: string | null | undefined, now: Date = new Date()): string {
  if (!iso) return "never";
  const ms = now.getTime() - new Date(iso).getTime();
  const min = Math.floor(ms / 60_000);
  if (min < 1) return "just now";
  if (min < 60) return `${min} min ago`;
  const h = Math.floor(min / 60);
  if (h < 24) return `${h} h ago`;
  const d = Math.floor(h / 24);
  if (d < 30) return `${d} day${d === 1 ? "" : "s"} ago`;
  return new Date(iso).toLocaleDateString();
}

/**
 * Builds an obsidian:// link that opens a note in the given vault.
 *
 * @param vault vault display name.
 * @param path vault-relative note path.
 */
export function obsidianLink(vault: string, path: string): string {
  return `obsidian://open?vault=${encodeURIComponent(vault)}&file=${encodeURIComponent(path.replace(/\.md$/i, ""))}`;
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

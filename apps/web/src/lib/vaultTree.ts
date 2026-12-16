import type { VaultNote } from "../types";

/** A folder node in the nested vault tree. */
export interface VaultTreeFolder {
  name: string;
  path: string;
  children: Map<string, VaultTreeFolder>;
  files: VaultTreeFile[];
  totalNotes: number;
}

/** A file leaf in the nested vault tree. */
export interface VaultTreeFile {
  id: string;
  name: string;
  path: string;
  status: VaultNote["status"];
  deckIds: string[];
}

/**
 * Builds a nested directory/file tree from flat vault note paths, optionally filtered by a query.
 *
 * @param notes flat list of notes inside one vault.
 * @param query optional case-insensitive substring filter applied to note paths.
 * @returns root folder node with recursive children and note counts.
 */
export function buildVaultTree(notes: VaultNote[], query = ""): VaultTreeFolder {
  const q = query.trim().toLowerCase();
  const filtered = q ? notes.filter((n) => n.path.toLowerCase().includes(q)) : notes;
  const root: VaultTreeFolder = { name: "", path: "", children: new Map(), files: [], totalNotes: 0 };

  for (const n of filtered) {
    const parts = n.path.split("/").filter(Boolean);
    if (parts.length === 0) continue;
    let cur = root;
    cur.totalNotes++;
    for (let i = 0; i < parts.length - 1; i++) {
      const seg = parts[i]!;
      const p = cur.path ? `${cur.path}/${seg}` : seg;
      let next = cur.children.get(seg);
      if (!next) {
        next = { name: seg, path: p, children: new Map(), files: [], totalNotes: 0 };
        cur.children.set(seg, next);
      }
      cur = next;
      cur.totalNotes++;
    }
    cur.files.push({
      id: n.id,
      name: parts[parts.length - 1]!,
      path: n.path,
      status: n.status,
      deckIds: n.deck_ids ?? [],
    });
  }
  return root;
}

/**
 * Derives top-level synced root folder names from a vault's notes for summary display.
 *
 * @param notes flat list of vault notes.
 * @returns sorted list of top-level folder labels (with trailing "/").
 */
export function syncedRoots(notes: VaultNote[]): string[] {
  const set = new Set<string>();
  for (const n of notes) {
    const idx = n.path.indexOf("/");
    if (idx > 0) set.add(`${n.path.slice(0, idx)}/`);
  }
  return [...set].sort((a, b) => a.localeCompare(b));
}

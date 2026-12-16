import type { VaultTreeFolder } from "../lib/vaultTree";
import { IconFile, IconFolder } from "./Icons";
import { Badge } from "./ui";

/** A vault folder/file selection key used by the Edit Sources modal. */
export interface SourceSelection {
  vaultId: string;
  kind: "file" | "folder";
  path: string;
}

/** Props for VaultTree. */
export interface VaultTreeProps {
  node: VaultTreeFolder;
  vaultId: string;
  expandedDirs: Set<string>;
  onToggleDir: (key: string) => void;
  forceExpand?: boolean;
  selectable?: boolean;
  selected?: SourceSelection[];
  onToggleSelect?: (kind: "file" | "folder", path: string) => void;
}

/**
 * Recursive nested folder/note tree shared by the read-only Vaults Explorer
 * and the selectable Edit Sources modal.
 */
export function VaultTree({
  node,
  vaultId,
  expandedDirs,
  onToggleDir,
  forceExpand = false,
  selectable = false,
  selected = [],
  onToggleSelect,
}: VaultTreeProps) {
  const dirs = [...node.children.values()].sort((a, b) => a.name.localeCompare(b.name));
  const files = [...node.files].sort((a, b) => a.name.localeCompare(b.name));

  const isDirect = (kind: "file" | "folder", path: string) =>
    selected.some((s) => s.vaultId === vaultId && s.kind === kind && s.path === path);

  const isCoveredByParent = (path: string) =>
    selected.some((s) => s.vaultId === vaultId && s.kind === "folder" && (s.path === "" || path.startsWith(`${s.path}/`)));

  return (
    <div className="tree-list">
      {dirs.map((dir) => {
        const key = `${vaultId}::${dir.path}`;
        const expanded = forceExpand || expandedDirs.has(key);
        const direct = selectable && isDirect("folder", dir.path);
        const inherited = selectable && !direct && isCoveredByParent(dir.path);
        return (
          <div key={dir.path} className="tree-node">
            <div
              className={`tree-row${direct ? " is-selected" : ""}`}
              onClick={() => onToggleDir(key)}
            >
              <div className="tree-row-main">
                <span className="tree-caret" aria-hidden="true">
                  {expanded ? "▾" : "▸"}
                </span>
                {selectable && (
                  <label
                    className="tree-check-hit"
                    onClick={(e) => e.stopPropagation()}
                  >
                    <input
                      type="checkbox"
                      className="tree-check"
                      checked={direct || inherited}
                      disabled={inherited}
                      onChange={() => onToggleSelect?.("folder", dir.path)}
                      aria-label={dir.path}
                    />
                  </label>
                )}
                <IconFolder width={18} height={18} className="tree-folder-icon" />
                <span className="tree-name is-folder">{dir.name}</span>
                <span className="muted small">{dir.totalNotes}</span>
              </div>
              <div className="tree-row-meta">
                {inherited && <span className="muted small">via parent</span>}
              </div>
            </div>
            {expanded && (
              <div className="tree-children">
                <VaultTree
                  node={dir}
                  vaultId={vaultId}
                  expandedDirs={expandedDirs}
                  onToggleDir={onToggleDir}
                  forceExpand={forceExpand}
                  selectable={selectable}
                  selected={selected}
                  onToggleSelect={onToggleSelect}
                />
              </div>
            )}
          </div>
        );
      })}

      {files.map((f) => {
        const direct = selectable && isDirect("file", f.path);
        const inherited = selectable && !direct && isCoveredByParent(f.path);
        const clickable = selectable && !inherited;
        return (
          <div
            key={f.path}
            className={`tree-row is-file${direct ? " is-selected" : ""}${clickable ? " is-clickable" : ""}`}
            onClick={clickable ? () => onToggleSelect?.("file", f.path) : undefined}
          >
            <div className="tree-row-main">
              {selectable && (
                <label className="tree-check-hit" onClick={(e) => e.stopPropagation()}>
                  <input
                    type="checkbox"
                    className="tree-check"
                    checked={direct || inherited}
                    disabled={inherited}
                    onChange={() => onToggleSelect?.("file", f.path)}
                    aria-label={f.path}
                  />
                </label>
              )}
              <IconFile width={18} height={18} className="tree-file-icon" />
              <span className={`tree-name${inherited ? " is-dim" : ""}`}>{f.name}</span>
            </div>
            <div className="tree-row-meta">
              {inherited && <span className="muted small">via folder</span>}
              {!selectable && f.deckIds.length > 0 && (
                <Badge kind="unchanged">
                  {f.deckIds.length} {f.deckIds.length === 1 ? "deck" : "decks"}
                </Badge>
              )}
              <Badge kind={f.status}>{f.status}</Badge>
            </div>
          </div>
        );
      })}
    </div>
  );
}

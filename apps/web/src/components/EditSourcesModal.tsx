import { useEffect, useMemo, useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { api } from "../api";
import { buildVaultTree } from "../lib/vaultTree";
import type { Source } from "../types";
import { IconClose } from "./Icons";
import { Badge, ErrorBox, Loading, SourcePath } from "./ui";
import { VaultTree, type SourceSelection } from "./VaultTree";

/** Props for EditSourcesModal. */
export interface EditSourcesModalProps {
  open: boolean;
  deckId: string;
  deckName: string;
  attached: Source[];
  onClose: () => void;
}

/** Unique composite key for diffing source bindings. */
function selKey(s: SourceSelection): string {
  return `${s.vaultId}::${s.kind}::${s.path}`;
}

/**
 * Fixed-height Edit Sources modal matching the VaultDeck mockup:
 * tick/untick synced folders and notes per vault, then review the Add/Remove diff before saving.
 */
export function EditSourcesModal({ open, deckId, deckName, attached, onClose }: EditSourcesModalProps) {
  const qc = useQueryClient();
  const vaults = useQuery({ queryKey: ["vaults"], queryFn: api.vaults, enabled: open });

  const [vaultId, setVaultId] = useState("");
  const [search, setSearch] = useState("");
  const [step, setStep] = useState<"pick" | "confirm">("pick");
  const [draft, setDraft] = useState<SourceSelection[]>([]);
  const [expandedDirs, setExpandedDirs] = useState<Set<string>>(new Set());

  const activeVaultId = vaultId || vaults.data?.[0]?.id || "";
  const vaultNotes = useQuery({
    queryKey: ["vaultNotes", activeVaultId],
    queryFn: () => api.vaultNotes(activeVaultId),
    enabled: open && activeVaultId !== "",
  });

  useEffect(() => {
    if (!open) return;
    setDraft(attached.map((s) => ({ vaultId: s.vault_id, kind: s.kind, path: s.path })));
    setStep("pick");
    setSearch("");
  }, [open, attached]);

  useEffect(() => {
    if (!open || !vaultNotes.data || !activeVaultId) return;
    const next = new Set<string>();
    for (const n of vaultNotes.data) {
      const idx = n.path.indexOf("/");
      if (idx > 0) next.add(`${activeVaultId}::${n.path.slice(0, idx)}`);
    }
    setExpandedDirs((prev) => (prev.size > 0 ? prev : next));
  }, [open, vaultNotes.data, activeVaultId]);

  const diff = useMemo(() => {
    const origKeys = new Set(attached.map((s) => selKey({ vaultId: s.vault_id, kind: s.kind, path: s.path })));
    const draftKeys = new Set(draft.map(selKey));
    const added = draft.filter((s) => !origKeys.has(selKey(s)));
    const removed = attached.filter((s) => !draftKeys.has(selKey({ vaultId: s.vault_id, kind: s.kind, path: s.path })));
    return { added, removed };
  }, [attached, draft]);

  const commit = useMutation({
    mutationFn: async () => {
      for (const s of diff.added) {
        await api.addDeckSource(deckId, { vault_id: s.vaultId, kind: s.kind, path: s.path });
      }
      for (const s of diff.removed) {
        await api.removeSource(s.id);
      }
    },
    onSuccess: async () => {
      await qc.invalidateQueries({ queryKey: ["sources", deckId] });
      await qc.invalidateQueries({ queryKey: ["notes", deckId] });
      await qc.invalidateQueries({ queryKey: ["deck", deckId] });
      await qc.invalidateQueries({ queryKey: ["decks"] });
      await qc.invalidateQueries({ queryKey: ["vaults"] });
      await qc.invalidateQueries({ queryKey: ["vaultNotes"] });
      onClose();
    },
  });

  if (!open) return null;

  const vaultNameOf = (id: string) => vaults.data?.find((v) => v.id === id)?.name ?? id.slice(0, 8);
  const tree = buildVaultTree(vaultNotes.data ?? [], search);
  const hasChanges = diff.added.length > 0 || diff.removed.length > 0;

  const toggleDir = (key: string) => {
    setExpandedDirs((prev) => {
      const next = new Set(prev);
      if (next.has(key)) next.delete(key);
      else next.add(key);
      return next;
    });
  };

  const toggleSelect = (kind: "file" | "folder", path: string) => {
    const item: SourceSelection = { vaultId: activeVaultId, kind, path };
    const k = selKey(item);
    setDraft((prev) => (prev.some((x) => selKey(x) === k) ? prev.filter((x) => selKey(x) !== k) : [...prev, item]));
  };

  return (
    <div
      className="modal-backdrop"
      onClick={(e) => {
        if (e.target === e.currentTarget && !commit.isPending) onClose();
      }}
    >
      <div className="modal-dialog modal-sources" role="dialog" aria-modal="true" aria-label={`Edit sources — ${deckName}`}>
        <header className="modal-head">
          <div>
            <h3>
              Edit sources — <span className="text-accent">{deckName}</span>
            </h3>
            <p className="muted small" style={{ margin: "2px 0 0" }}>
              Check or uncheck synced folders and notes, then save your changes.
            </p>
          </div>
          <button type="button" className="btn-secondary btn-sm" disabled={commit.isPending} onClick={onClose}>
            <IconClose width={14} height={14} />
          </button>
        </header>

        {step === "pick" ? (
          <div className="modal-sources-body">
            <div className="modal-sources-bar">
              <select
                value={activeVaultId}
                onChange={(e) => setVaultId(e.target.value)}
                aria-label="Select vault"
              >
                {(vaults.data ?? []).map((v) => (
                  <option key={v.id} value={v.id}>
                    {v.name} ({v.notes} notes)
                  </option>
                ))}
              </select>
              <input
                type="search"
                value={search}
                onChange={(e) => setSearch(e.target.value)}
                placeholder="Filter folders or notes..."
                aria-label="Filter folders or notes"
              />
            </div>

            <div className="modal-sources-tree">
              {vaults.isPending || vaultNotes.isPending ? (
                <Loading />
              ) : vaults.isError ? (
                <ErrorBox error={vaults.error} />
              ) : vaultNotes.isError ? (
                <ErrorBox error={vaultNotes.error} />
              ) : (vaults.data?.length ?? 0) === 0 ? (
                <p className="muted small" style={{ textAlign: "center", padding: "2rem 0" }}>
                  No synced vaults yet. Connect Obsidian or generate mock data in Dev Tools.
                </p>
              ) : tree.totalNotes === 0 ? (
                <p className="muted small" style={{ textAlign: "center", padding: "2rem 0" }}>
                  No synced folders or notes match "{search}".
                </p>
              ) : (
                <VaultTree
                  node={tree}
                  vaultId={activeVaultId}
                  expandedDirs={expandedDirs}
                  onToggleDir={toggleDir}
                  forceExpand={search.trim() !== ""}
                  selectable
                  selected={draft}
                  onToggleSelect={toggleSelect}
                />
              )}
            </div>

            <footer className="modal-foot modal-sources-foot">
              <span className="muted small">
                {!hasChanges ? (
                  `${draft.length} ${draft.length === 1 ? "source" : "sources"} selected · No changes`
                ) : (
                  <strong style={{ color: "var(--fg)" }}>
                    {[
                      diff.added.length > 0 ? `+${diff.added.length} added` : "",
                      diff.removed.length > 0 ? `-${diff.removed.length} removed` : "",
                    ]
                      .filter(Boolean)
                      .join(" · ")}
                  </strong>
                )}
              </span>
              <div className="row">
                <button type="button" className="btn-secondary" onClick={onClose}>
                  Cancel
                </button>
                <button type="button" className="primary" disabled={!hasChanges} onClick={() => setStep("confirm")}>
                  Save changes
                </button>
              </div>
            </footer>
          </div>
        ) : (
          <div className="modal-sources-body">
            <div className="modal-sources-tree form-stack">
              <div>
                <h3>Confirm source changes</h3>
                <p className="muted small" style={{ margin: "4px 0 0" }}>
                  Review what will be added or removed from this deck. Existing cards and review history are never deleted.
                </p>
              </div>
              {diff.added.length > 0 && (
                <div className="diff-card">
                  <div>
                    <Badge kind="active">Add ({diff.added.length})</Badge>
                  </div>
                  <ul className="diff-list">
                    {diff.added.map((s) => (
                      <li key={selKey(s)}>
                        <SourcePath vaultName={vaultNameOf(s.vaultId)} path={s.path} kind={s.kind} />
                      </li>
                    ))}
                  </ul>
                </div>
              )}
              {diff.removed.length > 0 && (
                <div className="diff-card">
                  <div>
                    <Badge kind="failed">Remove ({diff.removed.length})</Badge>
                  </div>
                  <ul className="diff-list">
                    {diff.removed.map((s) => (
                      <li key={s.id}>
                        <SourcePath vaultName={s.vault_name} path={s.path} kind={s.kind} />
                      </li>
                    ))}
                  </ul>
                </div>
              )}
              <ErrorBox error={commit.error} />
            </div>

            <footer className="modal-foot">
              <button type="button" className="btn-secondary" disabled={commit.isPending} onClick={() => setStep("pick")}>
                Back
              </button>
              <button type="button" className="primary" disabled={commit.isPending} onClick={() => commit.mutate()}>
                Confirm & Save
              </button>
            </footer>
          </div>
        )}
      </div>
    </div>
  );
}

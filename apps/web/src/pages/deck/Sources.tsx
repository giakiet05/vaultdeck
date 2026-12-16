import { useState } from "react";
import { useParams } from "react-router";
import { useQuery } from "@tanstack/react-query";
import { api } from "../../api";
import { EditSourcesModal } from "../../components/EditSourcesModal";
import { IconFile } from "../../components/Icons";
import { Badge, ErrorBox, Loading, SourcePath } from "../../components/ui";
import { useT } from "../../i18n";
import { timeAgo } from "../../lib/format";
import type { DeckNote, Source } from "../../types";
import { useDeck } from "./DeckLayout";

/**
 * Deck sources tab matching the VaultDeck mockup:
 * read-only list of attached sources (click row to expand tracked notes),
 * with an "Edit sources" button that opens the fixed-height picker & confirmation modal.
 */
export function DeckSources() {
  const { t } = useT();
  const { id = "" } = useParams();
  const { deck: d } = useDeck();
  const sources = useQuery({ queryKey: ["sources", id], queryFn: () => api.deckSources(id) });
  const notes = useQuery({ queryKey: ["notes", id], queryFn: () => api.deckNotes(id) });
  const [open, setOpen] = useState<Set<string>>(new Set());
  const [editModalOpen, setEditModalOpen] = useState(false);

  const toggle = (key: string) => {
    const next = new Set(open);
    if (next.has(key)) next.delete(key);
    else next.add(key);
    setOpen(next);
  };

  if (sources.isPending || notes.isPending) return <Loading />;
  if (sources.isError) return <ErrorBox error={sources.error} />;
  if (notes.isError) return <ErrorBox error={notes.error} />;

  const orphans = notes.data.filter((n) => n.source_ids.length === 0);

  return (
    <div className="page-stack">
      <div className="panel-card sources-header-bar">
        <div>
          <h2>Attached sources ({sources.data.length})</h2>
          <p className="muted small" style={{ margin: "2px 0 0" }}>
            Click a source to inspect its tracked notes and sync status.
          </p>
        </div>
        <button type="button" className="primary" onClick={() => setEditModalOpen(true)}>
          Edit sources
        </button>
      </div>

      {sources.data.length === 0 ? (
        <div className="panel-card" style={{ textAlign: "center", padding: "2rem" }}>
          <p className="muted small" style={{ margin: "0 0 0.85rem" }}>
            {t("sources.none", { deck: d.name })}
          </p>
          <button type="button" className="primary" onClick={() => setEditModalOpen(true)}>
            Edit sources
          </button>
        </div>
      ) : (
        <div className="source-cards">
          {sources.data.map((s) => {
            const covered = notes.data.filter((n) => n.source_ids.includes(s.id));
            const expanded = open.has(s.id);
            return (
              <div key={s.id} className="panel-card source-card-box">
                <button
                  type="button"
                  className="source-header-btn"
                  aria-expanded={expanded}
                  onClick={() => toggle(s.id)}
                >
                  <span className="source-header-left">
                    <span className="tree-caret" aria-hidden="true">
                      {expanded ? "▾" : "▸"}
                    </span>
                    <SourcePath
                      vaultName={s.vault_name}
                      path={s.path}
                      kind={s.kind}
                      fallback={t("overview.wholeVault")}
                    />
                    <span className="sr-only">
                      {s.vault_name}/{s.path || t("overview.wholeVault")}
                    </span>
                  </span>
                  <span className="muted small">{t("common.notes", { n: covered.length })}</span>
                </button>
                {expanded && <NoteList notes={covered} source={s} />}
              </div>
            );
          })}

          {orphans.length > 0 && (
            <div className="panel-card source-card-box">
              <button
                type="button"
                className="source-header-btn"
                aria-expanded={open.has("")}
                onClick={() => toggle("")}
              >
                <span className="source-header-left">
                  <span className="tree-caret" aria-hidden="true">
                    {open.has("") ? "▾" : "▸"}
                  </span>
                  <span>{t("sources.other")}</span>
                </span>
                <span className="muted small">{t("sources.otherCount", { n: orphans.length })}</span>
              </button>
              {open.has("") && <NoteList notes={orphans} />}
            </div>
          )}
        </div>
      )}

      <EditSourcesModal
        open={editModalOpen}
        deckId={id}
        deckName={d.name}
        attached={sources.data}
        onClose={() => setEditModalOpen(false)}
      />
    </div>
  );
}

/** Notes inside one expanded source, stripping the source folder prefix when applicable. */
function NoteList({ notes, source }: { notes: DeckNote[]; source?: Source }) {
  const { t, locale } = useT();
  if (notes.length === 0) {
    return (
      <p className="muted small source-notes-empty">
        {t("sources.noNotes")}
      </p>
    );
  }
  const prefix = source?.kind === "folder" && source.path ? `${source.path}/` : "";
  return (
    <ul className="source-notes-list">
      {notes.map((n) => (
        <li key={n.id}>
          <span className="source-note-name">
            <IconFile width={14} height={14} className="tree-file-icon" />
            <span title={n.path}>{prefix && n.path.startsWith(prefix) ? n.path.slice(prefix.length) : n.path}</span>
          </span>
          <span className="row small">
            <Badge kind={n.status}>{t(`noteStatus.${n.status}`)}</Badge>
            <span className="muted">{t("common.cards", { n: n.cards })}</span>
            <span className="muted">{timeAgo(n.updated_at, new Date(), t, locale)}</span>
          </span>
        </li>
      ))}
    </ul>
  );
}

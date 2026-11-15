import { useState } from "react";
import { useParams } from "react-router";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { api } from "../../api";
import { Badge, ErrorBox, Loading } from "../../components/ui";
import { useT } from "../../i18n";
import { timeAgo } from "../../lib/format";
import type { DeckNote, Source } from "../../types";
import { useDeck } from "./DeckLayout";

/** Deck sources tab: each Obsidian source (note/folder) expands to the notes it covers. */
export function DeckSources() {
  const { t } = useT();
  const { id = "" } = useParams();
  const { deck: d } = useDeck();
  const qc = useQueryClient();
  const sources = useQuery({ queryKey: ["sources", id], queryFn: () => api.deckSources(id) });
  const notes = useQuery({ queryKey: ["notes", id], queryFn: () => api.deckNotes(id) });
  const [open, setOpen] = useState<Set<string>>(new Set());

  const removeSource = useMutation({
    mutationFn: (sourceId: string) => api.removeSource(sourceId),
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: ["sources", id] });
      void qc.invalidateQueries({ queryKey: ["notes", id] });
      void qc.invalidateQueries({ queryKey: ["deck", id] });
    },
  });

  /** Expands or collapses one group. */
  const toggle = (key: string) => {
    const next = new Set(open);
    if (next.has(key)) next.delete(key);
    else next.add(key);
    setOpen(next);
  };

  if (sources.isPending || notes.isPending) return <Loading />;
  if (sources.isError) return <ErrorBox error={sources.error} />;
  if (notes.isError) return <ErrorBox error={notes.error} />;

  // Notes no source covers anymore (kept for their cards) still need a home.
  const orphans = notes.data.filter((n) => n.source_ids.length === 0);

  return (
    <>
      <ErrorBox error={removeSource.error} />
      {sources.data.length === 0 && (
        <p className="muted">{t("sources.none", { deck: d.name })}</p>
      )}
      <ul className="plain-list source-list">
        {sources.data.map((s) => {
          const covered = notes.data.filter((n) => n.source_ids.includes(s.id));
          const expanded = open.has(s.id);
          return (
            <li key={s.id}>
              <div className="source-row">
                <button type="button" className="source-toggle" aria-expanded={expanded} onClick={() => toggle(s.id)}>
                  <span className="caret" aria-hidden>
                    ›
                  </span>
                  <Badge kind={s.kind}>{t(`kind.${s.kind}`)}</Badge> {s.vault_name}/{s.path || t("overview.wholeVault")}
                  <span className="muted small"> · {t("common.notes", { n: covered.length })}</span>
                </button>
                <button
                  type="button"
                  className="small danger-text"
                  onClick={() => {
                    if (confirm(t("sources.confirmRemove", { path: s.path || t("sources.wholeVault") })))
                      removeSource.mutate(s.id);
                  }}
                >
                  {t("common.remove")}
                </button>
              </div>
              {expanded && <NoteList notes={covered} source={s} />}
            </li>
          );
        })}
        {orphans.length > 0 && (
          <li>
            <div className="source-row">
              <button type="button" className="source-toggle" aria-expanded={open.has("")} onClick={() => toggle("")}>
                <span className="caret" aria-hidden>
                  ›
                </span>
                {t("sources.other")}
                <span className="muted small"> · {t("sources.otherCount", { n: orphans.length })}</span>
              </button>
            </div>
            {open.has("") && <NoteList notes={orphans} />}
          </li>
        )}
      </ul>
    </>
  );
}

/**
 * Notes inside one expanded source.
 * @param notes notes to list.
 * @param source the source they belong to; folder paths are shown relative to it.
 */
function NoteList({ notes, source }: { notes: DeckNote[]; source?: Source }) {
  const { t, locale } = useT();
  if (notes.length === 0) return <p className="muted small note-list-empty">{t("sources.noNotes")}</p>;
  const prefix = source?.kind === "folder" && source.path ? `${source.path}/` : "";
  return (
    <ul className="plain-list note-list">
      {notes.map((n) => (
        <li key={n.id}>
          <span className="note-path" title={n.path}>
            {prefix && n.path.startsWith(prefix) ? n.path.slice(prefix.length) : n.path}
          </span>
          <span className="row small">
            <Badge kind={n.status}>{t(`noteStatus.${n.status}`)}</Badge>
            <span>{t("common.cards", { n: n.cards })}</span>
            <span className="muted">{timeAgo(n.updated_at, new Date(), t, locale)}</span>
          </span>
        </li>
      ))}
    </ul>
  );
}

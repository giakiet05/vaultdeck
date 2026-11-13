import { useState } from "react";
import { Link, useParams } from "react-router";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { api } from "../api";
import { CardEditor } from "../components/CardEditor";
import { CardFace } from "../components/CardFace";
import { Badge, ErrorBox, Loading } from "../components/ui";
import type { Card, CardInput } from "../types";

/** Lists a deck's AI-generated drafts for editing, approval or rejection. */
export function DraftsPage() {
  const { id = "" } = useParams();
  const qc = useQueryClient();
  const deck = useQuery({ queryKey: ["deck", id], queryFn: () => api.deck(id) });
  const drafts = useQuery({
    queryKey: ["drafts", id],
    queryFn: () => api.cards({ deck_id: id, status: "draft", limit: 500 }),
  });
  const [selected, setSelected] = useState<Set<string>>(new Set());

  /** Refreshes everything that depends on drafts. */
  const refresh = () => {
    setSelected(new Set());
    void qc.invalidateQueries({ queryKey: ["drafts", id] });
    void qc.invalidateQueries({ queryKey: ["deck", id] });
    void qc.invalidateQueries({ queryKey: ["decks"] });
    void qc.invalidateQueries({ queryKey: ["stats"] });
  };
  const approve = useMutation({ mutationFn: (ids?: string[]) => api.approveDrafts(id, ids), onSuccess: refresh });
  const reject = useMutation({ mutationFn: (ids?: string[]) => api.rejectDrafts(id, ids), onSuccess: refresh });

  if (drafts.isPending) return <Loading what="Loading drafts" />;
  if (drafts.isError) return <ErrorBox error={drafts.error} />;
  const cards = drafts.data.cards;
  const ids = [...selected];

  // Group cards by source note so related drafts are reviewed together.
  const groups = new Map<string, Card[]>();
  for (const c of cards) {
    const k = c.note_path ?? "(manual)";
    groups.set(k, [...(groups.get(k) ?? []), c]);
  }

  return (
    <section>
      <p>
        <Link to={`/decks/${id}`}>← {deck.data?.name ?? "Deck"}</Link>
      </p>
      <h1>Drafts ({cards.length})</h1>
      {cards.length === 0 ? (
        <p className="muted">No drafts. Press Sync on the deck page after adding or editing notes.</p>
      ) : (
        <div className="row wrap sticky-actions">
          <button type="button" className="primary" disabled={approve.isPending} onClick={() => approve.mutate(undefined)}>
            Approve all
          </button>
          <button type="button" disabled={ids.length === 0 || approve.isPending} onClick={() => approve.mutate(ids)}>
            Approve selected ({ids.length})
          </button>
          <button type="button" disabled={ids.length === 0 || reject.isPending} onClick={() => reject.mutate(ids)}>
            Reject selected
          </button>
          <button
            type="button"
            className="danger-text"
            disabled={reject.isPending}
            onClick={() => confirm("Delete every draft of this deck?") && reject.mutate(undefined)}
          >
            Reject all
          </button>
          {approve.data && (
            <span className="ok small">
              Approved {approve.data.approved}
              {approve.data.archived > 0 ? `, archived ${approve.data.archived} outdated` : ""}.
            </span>
          )}
        </div>
      )}
      <ErrorBox error={approve.error ?? reject.error} />

      {[...groups.entries()].map(([note, group]) => (
        <div key={note} className="draft-group">
          <h3>{note}</h3>
          {group.map((c) => (
            <DraftItem
              key={c.id}
              card={c}
              checked={selected.has(c.id)}
              onToggle={() => {
                const next = new Set(selected);
                if (next.has(c.id)) next.delete(c.id);
                else next.add(c.id);
                setSelected(next);
              }}
              onChanged={refresh}
            />
          ))}
        </div>
      ))}
    </section>
  );
}

/** One draft with inline edit, regenerate and reject. */
function DraftItem({ card, checked, onToggle, onChanged }: { card: Card; checked: boolean; onToggle: () => void; onChanged: () => void }) {
  const [editing, setEditing] = useState(false);
  const save = useMutation({
    mutationFn: (input: CardInput) => api.updateCard(card.id, input),
    onSuccess: () => {
      setEditing(false);
      onChanged();
    },
  });
  const regen = useMutation({ mutationFn: () => api.regenerateCard(card.id), onSuccess: onChanged });
  const del = useMutation({ mutationFn: () => api.deleteCard(card.id), onSuccess: onChanged });

  return (
    <div className={`draft ${checked ? "selected" : ""}`}>
      <div className="draft-head">
        <label className="inline">
          <input type="checkbox" checked={checked} onChange={onToggle} /> <Badge kind={card.type}>{card.type}</Badge>
          {card.data.reversed && <Badge kind="muted">reverse side</Badge>}
        </label>
        <span className="row">
          <button type="button" className="small" onClick={() => setEditing(!editing)}>
            {editing ? "Close" : "Edit"}
          </button>
          <button type="button" className="small" disabled={regen.isPending} onClick={() => regen.mutate()}>
            {regen.isPending ? "Regenerating…" : "Regenerate"}
          </button>
          <button type="button" className="small danger-text" disabled={del.isPending} onClick={() => del.mutate()}>
            Reject
          </button>
        </span>
      </div>
      {editing ? (
        <CardEditor initial={card} busy={save.isPending} onSave={(i) => save.mutate(i)} onCancel={() => setEditing(false)} />
      ) : (
        <CardFace card={card} revealed />
      )}
      {card.tags.length > 0 && <p className="tags">{card.tags.map((t) => `#${t}`).join(" ")}</p>}
      <ErrorBox error={save.error ?? regen.error ?? del.error} />
    </div>
  );
}

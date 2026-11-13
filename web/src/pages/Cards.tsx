import { useState } from "react";
import { useSearchParams } from "react-router";
import { keepPreviousData, useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { api } from "../api";
import { CardEditor } from "../components/CardEditor";
import { Badge, ErrorBox, Loading } from "../components/ui";
import { formatInterval } from "../lib/format";
import type { Card, CardInput } from "../types";

const PAGE = 50;

/** Card browser with filters, search, editing and manual card creation. */
export function CardsPage() {
  const [params, setParams] = useSearchParams();
  const deck = params.get("deck") ?? "";
  const status = params.get("status") ?? "";
  const type = params.get("type") ?? "";
  const q = params.get("q") ?? "";
  const offset = Number(params.get("offset") ?? 0);
  const qc = useQueryClient();
  const [editing, setEditing] = useState<Card | "new" | null>(null);

  const decks = useQuery({ queryKey: ["decks"], queryFn: api.decks });
  const cards = useQuery({
    queryKey: ["cards", deck, status, type, q, offset],
    queryFn: () => api.cards({ deck_id: deck, status, type, q, limit: PAGE, offset }),
    placeholderData: keepPreviousData,
  });

  /** Updates one filter and resets paging. */
  const setFilter = (k: string, v: string) => {
    const next = new URLSearchParams(params);
    if (v) next.set(k, v);
    else next.delete(k);
    if (k !== "offset") next.delete("offset");
    setParams(next);
  };

  const refresh = () => {
    setEditing(null);
    void qc.invalidateQueries({ queryKey: ["cards"] });
    void qc.invalidateQueries({ queryKey: ["decks"] });
  };
  const save = useMutation({
    mutationFn: (input: CardInput) =>
      editing === "new" ? api.createCard(deck, input) : api.updateCard((editing as Card).id, input),
    onSuccess: refresh,
  });
  const action = useMutation({
    mutationFn: ({ c, op }: { c: Card; op: "archive" | "unarchive" | "delete" }) =>
      op === "archive" ? api.archiveCard(c.id) : op === "unarchive" ? api.unarchiveCard(c.id) : api.deleteCard(c.id),
    onSuccess: refresh,
  });

  return (
    <section>
      <h1>Cards</h1>
      <div className="filters">
        <select aria-label="Deck" value={deck} onChange={(e) => setFilter("deck", e.target.value)}>
          <option value="">All decks</option>
          {decks.data?.map((d) => (
            <option key={d.id} value={d.id}>
              {d.name}
            </option>
          ))}
        </select>
        <select aria-label="Status" value={status} onChange={(e) => setFilter("status", e.target.value)}>
          <option value="">Not archived</option>
          <option value="active">Active</option>
          <option value="draft">Draft</option>
          <option value="stale">Stale</option>
          <option value="archived">Archived</option>
        </select>
        <select aria-label="Type" value={type} onChange={(e) => setFilter("type", e.target.value)}>
          <option value="">All types</option>
          <option value="basic">Basic</option>
          <option value="cloze">Cloze</option>
          <option value="mcq">Multiple choice</option>
          <option value="reversed">Reversed</option>
        </select>
        <form
          onSubmit={(e) => {
            e.preventDefault();
            setFilter("q", String(new FormData(e.currentTarget).get("q") ?? ""));
          }}
        >
          <input name="q" type="search" placeholder="Search text" defaultValue={q} aria-label="Search" />
        </form>
        <button type="button" disabled={!deck} title={deck ? "" : "Pick a deck first"} onClick={() => setEditing("new")}>
          New card
        </button>
      </div>

      {editing && (
        <div className="panel">
          <h3>{editing === "new" ? "New card" : "Edit card"}</h3>
          <CardEditor
            initial={editing === "new" ? undefined : editing}
            busy={save.isPending}
            onSave={(i) => save.mutate(i)}
            onCancel={() => setEditing(null)}
          />
          <ErrorBox error={save.error} />
        </div>
      )}
      <ErrorBox error={action.error} />

      {cards.isPending ? (
        <Loading />
      ) : cards.isError ? (
        <ErrorBox error={cards.error} />
      ) : (
        <>
          <p className="muted small">{cards.data.total} cards</p>
          <table className="table cards-table">
            <thead>
              <tr>
                <th>Front</th>
                <th>Type</th>
                <th>Status</th>
                <th>Due</th>
                <th />
              </tr>
            </thead>
            <tbody>
              {cards.data.cards.map((c) => (
                <tr key={c.id}>
                  <td className="clip" title={c.front}>
                    {c.front}
                    {c.note_path && <div className="muted small">{c.note_path}</div>}
                  </td>
                  <td>
                    <Badge kind={c.type}>{c.type}</Badge>
                  </td>
                  <td>
                    <Badge kind={c.status}>{c.status}</Badge>
                  </td>
                  <td>{c.status === "active" || c.status === "stale" ? (c.schedule.state === 0 ? "new" : formatInterval(c.schedule.due)) : "–"}</td>
                  <td className="row">
                    <button type="button" className="small" onClick={() => setEditing(c)}>
                      Edit
                    </button>
                    {c.status === "archived" ? (
                      <button type="button" className="small" onClick={() => action.mutate({ c, op: "unarchive" })}>
                        Restore
                      </button>
                    ) : (
                      c.status !== "draft" && (
                        <button type="button" className="small" onClick={() => action.mutate({ c, op: "archive" })}>
                          Archive
                        </button>
                      )
                    )}
                    <button
                      type="button"
                      className="small danger-text"
                      onClick={() => confirm("Delete this card and its review history?") && action.mutate({ c, op: "delete" })}
                    >
                      Delete
                    </button>
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
          <div className="row">
            <button type="button" disabled={offset === 0} onClick={() => setFilter("offset", String(Math.max(0, offset - PAGE)))}>
              Previous
            </button>
            <button type="button" disabled={offset + PAGE >= cards.data.total} onClick={() => setFilter("offset", String(offset + PAGE))}>
              Next
            </button>
          </div>
        </>
      )}
    </section>
  );
}

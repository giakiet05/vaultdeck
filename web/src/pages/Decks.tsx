import { useState } from "react";
import { Link, useNavigate } from "react-router";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { api } from "../api";
import { Badge, ErrorBox, Loading } from "../components/ui";

/** Deck list with a quick "new deck" form. */
export function DecksPage() {
  const qc = useQueryClient();
  const nav = useNavigate();
  const decks = useQuery({ queryKey: ["decks"], queryFn: api.decks });
  const [name, setName] = useState("");
  const create = useMutation({
    mutationFn: () => api.createDeck({ name, description: "", options: {} }),
    onSuccess: async (d) => {
      await qc.invalidateQueries({ queryKey: ["decks"] });
      void nav(`/decks/${d.id}`);
    },
  });

  return (
    <section>
      <h1>Decks</h1>
      <form
        className="row"
        onSubmit={(e) => {
          e.preventDefault();
          if (name.trim()) create.mutate();
        }}
      >
        <input placeholder="New deck name" value={name} onChange={(e) => setName(e.target.value)} aria-label="New deck name" />
        <button type="submit" className="primary" disabled={create.isPending || !name.trim()}>
          Create
        </button>
      </form>
      <ErrorBox error={create.error} />
      <p className="muted small">
        Add notes to a deck from Obsidian: right-click a note or folder → <em>Add to ofs deck…</em>
      </p>

      {decks.isPending ? (
        <Loading />
      ) : decks.isError ? (
        <ErrorBox error={decks.error} />
      ) : (
        <table className="table">
          <thead>
            <tr>
              <th>Deck</th>
              <th>Notes</th>
              <th>Cards</th>
              <th>Due</th>
              <th>New</th>
              <th>Status</th>
            </tr>
          </thead>
          <tbody>
            {decks.data.map((d) => (
              <tr key={d.id}>
                <td>
                  <Link to={`/decks/${d.id}`}>{d.name}</Link>
                </td>
                <td>{d.counts.notes}</td>
                <td>{d.counts.active + d.counts.stale}</td>
                <td>{d.counts.due_now}</td>
                <td>{d.counts.new}</td>
                <td>
                  {d.counts.drafts > 0 && <Badge kind="draft">{d.counts.drafts} drafts</Badge>}
                  {d.needs_sync && <Badge kind="sync">needs sync</Badge>}
                </td>
              </tr>
            ))}
          </tbody>
        </table>
      )}
    </section>
  );
}

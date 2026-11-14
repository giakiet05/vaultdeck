import { useParams } from "react-router";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { api } from "../../api";
import { Badge, ErrorBox, Loading } from "../../components/ui";
import { obsidianLink, timeAgo } from "../../lib/format";
import { useDeck } from "./DeckLayout";

/** Deck notes tab: Obsidian sources of the deck and the notes they cover. */
export function DeckNotes() {
  const { id = "" } = useParams();
  const { deck: d } = useDeck();
  const qc = useQueryClient();
  const sources = useQuery({ queryKey: ["sources", id], queryFn: () => api.deckSources(id) });
  const notes = useQuery({ queryKey: ["notes", id], queryFn: () => api.deckNotes(id) });

  const removeSource = useMutation({
    mutationFn: (sourceId: string) => api.removeSource(sourceId),
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: ["sources", id] });
      void qc.invalidateQueries({ queryKey: ["notes", id] });
      void qc.invalidateQueries({ queryKey: ["deck", id] });
    },
  });

  return (
    <>
      <h2>Sources</h2>
      <ErrorBox error={sources.error ?? removeSource.error} />
      {sources.data?.length === 0 && (
        <p className="muted">No sources. In Obsidian, right-click a note or folder → Add to ofs deck… and pick “{d.name}”.</p>
      )}
      <ul className="plain-list">
        {sources.data?.map((s) => (
          <li key={s.id}>
            <span>
              <Badge kind={s.kind}>{s.kind}</Badge> {s.vault_name}/{s.path || "(whole vault)"}
            </span>
            <button
              type="button"
              className="small danger-text"
              onClick={() => {
                if (confirm(`Remove ${s.path || "the whole vault"} from this deck? Cards from notes it no longer covers will be archived on the next sync.`))
                  removeSource.mutate(s.id);
              }}
            >
              Remove
            </button>
          </li>
        ))}
      </ul>

      <h2>Notes</h2>
      {notes.isPending ? (
        <Loading />
      ) : notes.isError ? (
        <ErrorBox error={notes.error} />
      ) : notes.data.length === 0 ? (
        <p className="muted">No notes uploaded yet. Open Obsidian with the ofs plugin enabled.</p>
      ) : (
        <table className="table">
          <thead>
            <tr>
              <th>Note</th>
              <th>Status</th>
              <th>Cards</th>
              <th>Updated</th>
            </tr>
          </thead>
          <tbody>
            {notes.data.map((n) => (
              <tr key={n.id}>
                <td>
                  <a href={obsidianLink(n.vault_name, n.path)}>{n.path}</a>
                </td>
                <td>
                  <Badge kind={n.status}>{n.status}</Badge>
                </td>
                <td>{n.cards}</td>
                <td>{timeAgo(n.updated_at)}</td>
              </tr>
            ))}
          </tbody>
        </table>
      )}
    </>
  );
}

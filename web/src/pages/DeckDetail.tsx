import { useEffect, useState } from "react";
import { Link, useNavigate, useParams } from "react-router";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { api } from "../api";
import { OptionsForm } from "../components/OptionsForm";
import { Badge, ErrorBox, Loading, Stat } from "../components/ui";
import { obsidianLink, timeAgo } from "../lib/format";
import type { Deck, DeckOverrides, Job } from "../types";

/** Deck page: sync, sources, notes, options and jobs. */
export function DeckDetailPage() {
  const { id = "" } = useParams();
  const qc = useQueryClient();
  const nav = useNavigate();
  const deck = useQuery({ queryKey: ["deck", id], queryFn: () => api.deck(id) });
  const sources = useQuery({ queryKey: ["sources", id], queryFn: () => api.deckSources(id) });
  const notes = useQuery({ queryKey: ["notes", id], queryFn: () => api.deckNotes(id) });
  const settings = useQuery({ queryKey: ["settings"], queryFn: api.settings });
  const jobs = useQuery({
    queryKey: ["jobs", id],
    queryFn: () => api.deckJobs(id),
    // Poll while a job is active so progress updates live.
    refetchInterval: (q) => (q.state.data?.some((j: Job) => j.status === "queued" || j.status === "running") ? 1500 : false),
  });

  const activeJob = jobs.data?.find((j) => j.status === "queued" || j.status === "running");
  const [wasActive, setWasActive] = useState(false);
  useEffect(() => {
    if (activeJob) setWasActive(true);
    else if (wasActive) {
      setWasActive(false);
      void qc.invalidateQueries({ queryKey: ["deck", id] });
      void qc.invalidateQueries({ queryKey: ["notes", id] });
      void qc.invalidateQueries({ queryKey: ["decks"] });
    }
  }, [activeJob, wasActive, qc, id]);

  const sync = useMutation({
    mutationFn: () => api.sync(id),
    onSuccess: () => void qc.invalidateQueries({ queryKey: ["jobs", id] }),
  });
  const removeSource = useMutation({
    mutationFn: (sourceId: string) => api.removeSource(sourceId),
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: ["sources", id] });
      void qc.invalidateQueries({ queryKey: ["notes", id] });
      void qc.invalidateQueries({ queryKey: ["deck", id] });
    },
  });
  const del = useMutation({
    mutationFn: () => api.deleteDeck(id),
    onSuccess: async () => {
      await qc.invalidateQueries({ queryKey: ["decks"] });
      void nav("/decks");
    },
  });

  if (deck.isPending) return <Loading />;
  if (deck.isError) return <ErrorBox error={deck.error} />;
  const d = deck.data;

  return (
    <section>
      <div className="title-row">
        <h1>{d.name}</h1>
        {d.needs_sync && <Badge kind="sync">needs sync</Badge>}
      </div>
      {d.description && <p className="muted">{d.description}</p>}

      <div className="stats-row">
        <Stat label="notes" value={d.counts.notes} />
        <Stat label="active cards" value={d.counts.active} />
        <Stat label="due now" value={d.counts.due_now} />
        <Stat label="new" value={d.counts.new} />
        <Stat label="drafts" value={d.counts.drafts} />
      </div>

      <div className="row wrap">
        <button type="button" className="primary" disabled={sync.isPending || !!activeJob} onClick={() => sync.mutate()}>
          {activeJob ? "Generating…" : d.counts.pending_notes > 0 ? `Sync (${d.counts.pending_notes} notes)` : "Sync"}
        </button>
        <Link className="button" to={`/decks/${id}/drafts`}>
          Review drafts ({d.counts.drafts})
        </Link>
        <Link className="button" to={`/review?deck=${id}`}>
          Study this deck
        </Link>
        <Link className="button" to={`/cards?deck=${id}`}>
          Browse cards
        </Link>
      </div>
      <ErrorBox error={sync.error} />
      {activeJob && <JobProgress job={activeJob} />}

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

      <h2>Options</h2>
      {settings.data ? (
        <DeckOptions key={d.updated_at} deck={d} inherited={{ ...settings.data.generation, ...settings.data.review }} />
      ) : (
        <ErrorBox error={settings.error} />
      )}

      <h2>Recent sync jobs</h2>
      <ul className="plain-list">
        {jobs.data?.map((j) => (
          <li key={j.id}>
            <span>
              <Badge kind={j.status}>{j.status}</Badge> {timeAgo(j.created_at)} · {j.notes_done}/{j.notes_total} notes ·{" "}
              {j.cards_created} cards · {(j.tokens_in + j.tokens_out).toLocaleString()} tokens
            </span>
            {j.error && <pre className="job-error">{j.error}</pre>}
          </li>
        ))}
      </ul>

      <h2>Danger zone</h2>
      <button
        type="button"
        className="danger"
        disabled={del.isPending}
        onClick={() => {
          if (confirm(`Delete deck "${d.name}" with all its cards and review history? This cannot be undone.`)) del.mutate();
        }}
      >
        Delete deck
      </button>
      <ErrorBox error={del.error} />
    </section>
  );
}

/** Progress bar of a running job. */
function JobProgress({ job }: { job: Job }) {
  const pct = job.notes_total > 0 ? Math.round((job.notes_done / job.notes_total) * 100) : 0;
  return (
    <div className="progress" aria-label="generation progress">
      <div className="progress-fill" style={{ width: `${pct}%` }} />
      <span>
        {job.status === "queued" ? "Queued" : `Generating: ${job.notes_done}/${job.notes_total} notes, ${job.cards_created} cards`}
      </span>
    </div>
  );
}

/** Name, description and option overrides of a deck. */
function DeckOptions({ deck, inherited }: { deck: Deck; inherited: Parameters<typeof OptionsForm>[0]["inherited"] }) {
  const qc = useQueryClient();
  const [name, setName] = useState(deck.name);
  const [description, setDescription] = useState(deck.description);
  const [options, setOptions] = useState<DeckOverrides>(deck.options);
  const save = useMutation({
    mutationFn: () => api.updateDeck(deck.id, { name, description, options }),
    onSuccess: (d) => {
      qc.setQueryData(["deck", deck.id], d);
      void qc.invalidateQueries({ queryKey: ["decks"] });
    },
  });
  return (
    <form
      onSubmit={(e) => {
        e.preventDefault();
        save.mutate();
      }}
    >
      <div className="grid2">
        <label>
          Name
          <input value={name} onChange={(e) => setName(e.target.value)} required />
        </label>
        <label>
          Description
          <input value={description} onChange={(e) => setDescription(e.target.value)} />
        </label>
      </div>
      <OptionsForm deckMode value={options} inherited={inherited} onChange={setOptions} />
      <p className="muted small">Option changes apply to the next sync. Existing cards are not regenerated automatically.</p>
      <button type="submit" className="primary" disabled={save.isPending}>
        Save deck
      </button>
      {save.isSuccess && <span className="ok small"> Saved.</span>}
      <ErrorBox error={save.error} />
    </form>
  );
}

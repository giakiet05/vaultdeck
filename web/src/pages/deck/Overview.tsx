import { Link, useParams } from "react-router";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { api } from "../../api";
import { Badge, ErrorBox } from "../../components/ui";
import { timeAgo } from "../../lib/format";
import type { Job } from "../../types";
import { useDeck } from "./DeckLayout";

/** Deck overview tab: sync, study shortcuts and recent generation jobs. */
export function DeckOverview() {
  const { id = "" } = useParams();
  const { deck: d, activeJob } = useDeck();
  const qc = useQueryClient();
  const jobs = useQuery({ queryKey: ["jobs", id], queryFn: () => api.deckJobs(id) });

  const sync = useMutation({
    mutationFn: () => api.sync(id),
    onSuccess: () => void qc.invalidateQueries({ queryKey: ["jobs", id] }),
  });

  return (
    <>
      <div className="row wrap">
        <button type="button" className="primary" disabled={sync.isPending || !!activeJob} onClick={() => sync.mutate()}>
          {activeJob ? "Generating…" : d.counts.pending_notes > 0 ? `Sync (${d.counts.pending_notes} notes)` : "Sync"}
        </button>
        <Link className="button" to="drafts">
          Review drafts ({d.counts.drafts})
        </Link>
        <Link className="button" to={`/review?deck=${id}`}>
          Study this deck
        </Link>
      </div>
      <ErrorBox error={sync.error} />
      {activeJob && <JobProgress job={activeJob} />}

      {d.counts.notes === 0 && (
        <p className="muted">
          No notes yet. In Obsidian, right-click a note or folder → Add to ofs deck… and pick “{d.name}”. Sources are listed under{" "}
          <Link to="notes">Notes</Link>.
        </p>
      )}

      <h2>Recent sync jobs</h2>
      {jobs.data?.length === 0 && <p className="muted">No sync jobs yet.</p>}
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
    </>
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

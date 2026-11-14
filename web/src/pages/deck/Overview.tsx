import { Link, useParams } from "react-router";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { api } from "../../api";
import { Badge, ErrorBox } from "../../components/ui";
import { timeAgo } from "../../lib/format";
import type { Job } from "../../types";
import { useDeck } from "./DeckLayout";

/** Deck overview tab: sync, study shortcuts, sources summary and recent generation jobs. */
export function DeckOverview() {
  const { id = "" } = useParams();
  const { deck: d, activeJob } = useDeck();
  const qc = useQueryClient();
  const jobs = useQuery({ queryKey: ["jobs", id], queryFn: () => api.deckJobs(id) });
  const sources = useQuery({ queryKey: ["sources", id], queryFn: () => api.deckSources(id) });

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
        <Link className="button" to={`/review?deck=${id}&mode=deep`} title="Written challenges graded by the LLM">
          Deep study
        </Link>
      </div>
      <ErrorBox error={sync.error} />
      {activeJob && <JobProgress job={activeJob} />}

      <div className="title-row">
        <h2>Sources</h2>
        <Link className="small" to="sources">
          Manage
        </Link>
      </div>
      <ErrorBox error={sources.error} />
      {sources.data?.length === 0 && (
        <p className="muted">No sources yet. In Obsidian, right-click a note or folder → Add to ofs deck… and pick “{d.name}”.</p>
      )}
      <ul className="plain-list">
        {sources.data?.map((s) => (
          <li key={s.id}>
            <span>
              <Badge kind={s.kind}>{s.kind}</Badge> {s.vault_name}/{s.path || "(whole vault)"}
            </span>
          </li>
        ))}
      </ul>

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

import { Link, useParams } from "react-router";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { api } from "../../api";
import { Badge, ErrorBox } from "../../components/ui";
import { useT } from "../../i18n";
import { timeAgo } from "../../lib/format";
import type { Job } from "../../types";
import { useDeck } from "./DeckLayout";

/** Deck overview tab: sync, study shortcuts, sources summary and recent generation jobs. */
export function DeckOverview() {
  const { t, locale } = useT();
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
          {activeJob
            ? t("overview.generating")
            : d.counts.pending_notes > 0
              ? t("overview.syncNotes", { n: d.counts.pending_notes })
              : t("overview.sync")}
        </button>
        <Link className="button" to="drafts">
          {t("overview.reviewDrafts", { n: d.counts.drafts })}
        </Link>
        <Link className="button" to={`/review?deck=${id}`}>
          {t("overview.study")}
        </Link>
        <Link className="button" to={`/review?deck=${id}&mode=deep`} title={t("overview.deepHint")}>
          {t("overview.deep")}
        </Link>
      </div>
      <ErrorBox error={sync.error} />
      {activeJob && <JobProgress job={activeJob} />}

      <div className="title-row">
        <h2>{t("overview.sources")}</h2>
        <Link className="small" to="sources">
          {t("overview.manage")}
        </Link>
      </div>
      <ErrorBox error={sources.error} />
      {sources.data?.length === 0 && (
        <p className="muted">{t("overview.noSources", { deck: d.name })}</p>
      )}
      <ul className="plain-list">
        {sources.data?.map((s) => (
          <li key={s.id}>
            <span>
              <Badge kind={s.kind}>{t(`kind.${s.kind}`)}</Badge> {s.vault_name}/{s.path || t("overview.wholeVault")}
            </span>
          </li>
        ))}
      </ul>

      <h2>{t("overview.jobs")}</h2>
      {jobs.data?.length === 0 && <p className="muted">{t("overview.noJobs")}</p>}
      <ul className="plain-list">
        {jobs.data?.map((j) => (
          <li key={j.id}>
            <span>
              <Badge kind={j.status}>{t(`job.${j.status}`)}</Badge>{" "}
              {t("overview.jobLine", {
                ago: timeAgo(j.created_at, new Date(), t, locale),
                done: j.notes_done,
                total: j.notes_total,
                cards: j.cards_created,
                tokens: (j.tokens_in + j.tokens_out).toLocaleString(locale),
              })}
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
  const { t } = useT();
  const pct = job.notes_total > 0 ? Math.round((job.notes_done / job.notes_total) * 100) : 0;
  return (
    <div className="progress" aria-label={t("overview.progressAria")}>
      <div className="progress-fill" style={{ width: `${pct}%` }} />
      <span>
        {job.status === "queued"
          ? t("overview.queued")
          : t("overview.progress", { done: job.notes_done, total: job.notes_total, cards: job.cards_created })}
      </span>
    </div>
  );
}

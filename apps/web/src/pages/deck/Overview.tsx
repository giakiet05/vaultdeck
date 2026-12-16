import { Fragment } from "react";
import { Link, useParams } from "react-router";
import { useQuery } from "@tanstack/react-query";
import { api } from "../../api";
import { Badge, ErrorBox, SourcePath } from "../../components/ui";
import { useT } from "../../i18n";
import { timeAgo } from "../../lib/format";
import type { Job } from "../../types";
import { useDeck } from "./DeckLayout";

/** Deck overview tab: active job progress, attached sources summary and recent sync jobs table. */
export function DeckOverview() {
  const { t, locale } = useT();
  const { id = "" } = useParams();
  const { deck: d, activeJob } = useDeck();
  const jobs = useQuery({ queryKey: ["jobs", id], queryFn: () => api.deckJobs(id) });
  const sources = useQuery({ queryKey: ["sources", id], queryFn: () => api.deckSources(id) });

  return (
    <div className="page-stack">
      {activeJob && <JobProgress job={activeJob} />}

      <div className="overview-grid">
        <div className="panel-card">
          <div className="panel-head">
            <h2>{t("overview.sources")}</h2>
            <Link className="small" to="sources">
              {t("overview.manage")} →
            </Link>
          </div>
          <ErrorBox error={sources.error} />
          {sources.data?.length === 0 ? (
            <p className="muted small">{t("overview.noSources", { deck: d.name })}</p>
          ) : (
            <ul className="plain-list">
              {sources.data?.map((s) => (
                <li key={s.id} className="overview-source-item">
                  <SourcePath
                    vaultName={s.vault_name}
                    path={s.path}
                    kind={s.kind}
                    fallback={t("overview.wholeVault")}
                  />
                  <Badge kind={s.kind}>{t(`kind.${s.kind}`)}</Badge>
                </li>
              ))}
            </ul>
          )}
        </div>

        <div className="panel-card">
          <div className="panel-head">
            <h2>{t("overview.jobs")}</h2>
          </div>
          <ErrorBox error={jobs.error} />
          {jobs.data?.length === 0 ? (
            <p className="muted small">{t("overview.noJobs")}</p>
          ) : (
            <div className="table-wrap">
              <table className="table">
                <thead>
                  <tr>
                    <th>{t("overview.colStatus")}</th>
                    <th>{t("overview.colNotes")}</th>
                    <th>{t("overview.colCards")}</th>
                    <th>{t("overview.colTokens")}</th>
                    <th>{t("overview.colTime")}</th>
                  </tr>
                </thead>
                <tbody>
                  {jobs.data?.map((j) => (
                    <Fragment key={j.id}>
                      <tr>
                        <td>
                          <Badge kind={j.status}>{t(`job.${j.status}`)}</Badge>
                        </td>
                        <td>
                          {j.notes_done}/{j.notes_total}
                        </td>
                        <td>{j.cards_created}</td>
                        <td>{(j.tokens_in + j.tokens_out).toLocaleString(locale)}</td>
                        <td className="muted small">{timeAgo(j.created_at, new Date(), t, locale)}</td>
                      </tr>
                      {j.error && (
                        <tr className="job-error-row">
                          <td colSpan={5}>
                            <pre className="job-error">{j.error}</pre>
                          </td>
                        </tr>
                      )}
                    </Fragment>
                  ))}
                </tbody>
              </table>
            </div>
          )}
        </div>
      </div>
    </div>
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

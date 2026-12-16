import { useEffect, useState } from "react";
import { Link, NavLink, Outlet, useOutletContext, useParams } from "react-router";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { api } from "../../api";
import { Badge, ErrorBox, Loading, Stat } from "../../components/ui";
import { useT } from "../../i18n";
import type { Deck, Job } from "../../types";

/** Data every deck tab receives from the layout. */
export interface DeckContext {
  /** The deck being viewed. */
  deck: Deck;
  /** The queued or running generation job of the deck, if any. */
  activeJob: Job | undefined;
}

/**
 * Returns the deck loaded by DeckLayout.
 * @returns the deck and its active job; only valid inside a deck tab route.
 */
export function useDeck(): DeckContext {
  return useOutletContext<DeckContext>();
}

/**
 * Deck shell: header with Sync & Review actions, 5 KPI cards, and 5 navigation tabs.
 * Owns job polling so stats refresh when generation finishes, whichever tab is open.
 */
export function DeckLayout() {
  const { t } = useT();
  const { id = "" } = useParams();
  const qc = useQueryClient();
  const deck = useQuery({ queryKey: ["deck", id], queryFn: () => api.deck(id) });
  const jobs = useQuery({
    queryKey: ["jobs", id],
    queryFn: () => api.deckJobs(id),
    refetchInterval: (q) => (q.state.data?.some((j: Job) => j.status === "queued" || j.status === "running") ? 1500 : false),
  });
  const sync = useMutation({
    mutationFn: () => api.sync(id),
    onSuccess: () => void qc.invalidateQueries({ queryKey: ["jobs", id] }),
  });

  const activeJob = jobs.data?.find((j) => j.status === "queued" || j.status === "running");
  const [wasActive, setWasActive] = useState(false);
  useEffect(() => {
    if (activeJob) setWasActive(true);
    else if (wasActive) {
      setWasActive(false);
      void qc.invalidateQueries({ queryKey: ["deck", id] });
      void qc.invalidateQueries({ queryKey: ["notes", id] });
      void qc.invalidateQueries({ queryKey: ["drafts", id] });
      void qc.invalidateQueries({ queryKey: ["decks"] });
    }
  }, [activeJob, wasActive, qc, id]);

  if (deck.isPending) return <Loading />;
  if (deck.isError) return <ErrorBox error={deck.error} />;
  const d = deck.data;
  const context: DeckContext = { deck: d, activeJob };

  return (
    <section className="page-stack">
      <div className="deck-breadcrumb">
        <NavLink to="/decks" className="back-link">
          {t("deck.back")}
        </NavLink>
      </div>

      <div className="page-header deck-header">
        <div>
          <div className="title-row">
            <h1>{d.name}</h1>
            {d.needs_sync && <Badge kind="sync">{t("badge.needsSync")}</Badge>}
            {d.is_mock && <Badge kind="mock">{t("badge.mock")}</Badge>}
          </div>
          {d.description && <p className="muted small">{d.description}</p>}
        </div>
        <div className="header-actions">
          <button type="button" className="primary" disabled={sync.isPending || !!activeJob} onClick={() => sync.mutate()}>
            {activeJob
              ? t("overview.generating")
              : d.counts.pending_notes > 0
                ? t("overview.syncNotes", { n: d.counts.pending_notes })
                : t("overview.sync")}
          </button>
          <Link className="button btn-secondary" to={`/review?deck=${id}`}>
            {t("deck.review")}
          </Link>
        </div>
      </div>

      <ErrorBox error={sync.error} />

      <div className="stats-grid cols-5">
        <Stat label={t("deck.notes")} value={d.counts.notes} />
        <Stat label={t("deck.activeCards")} value={d.counts.active} />
        <Stat label={t("deck.dueNow")} value={d.counts.due_now} />
        <Stat label={t("deck.new")} value={d.counts.new} />
        <Stat label={t("deck.drafts")} value={d.counts.drafts} />
      </div>

      <nav className="tabs" aria-label={t("deck.sections")}>
        <NavLink to="" end>
          {t("deck.tabOverview")}
        </NavLink>
        <NavLink to="cards">{t("deck.tabCards")}</NavLink>
        <NavLink to="drafts">{d.counts.drafts > 0 ? t("deck.tabDraftsCount", { n: d.counts.drafts }) : t("deck.tabDrafts")}</NavLink>
        <NavLink to="sources">{t("deck.tabSources")}</NavLink>
        <NavLink to="settings">{t("deck.tabSettings")}</NavLink>
      </nav>

      <Outlet context={context} />
    </section>
  );
}

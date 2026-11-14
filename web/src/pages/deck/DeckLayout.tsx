import { useEffect, useState } from "react";
import { NavLink, Outlet, useOutletContext, useParams } from "react-router";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import { api } from "../../api";
import { Badge, ErrorBox, Loading, Stat } from "../../components/ui";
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
 * Deck shell: header, stats and tabs (overview, cards, drafts, sources, settings).
 * Owns the job polling so stats refresh when generation finishes, whichever tab is open.
 */
export function DeckLayout() {
  const { id = "" } = useParams();
  const qc = useQueryClient();
  const deck = useQuery({ queryKey: ["deck", id], queryFn: () => api.deck(id) });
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
      void qc.invalidateQueries({ queryKey: ["drafts", id] });
      void qc.invalidateQueries({ queryKey: ["decks"] });
    }
  }, [activeJob, wasActive, qc, id]);

  if (deck.isPending) return <Loading />;
  if (deck.isError) return <ErrorBox error={deck.error} />;
  const d = deck.data;
  const context: DeckContext = { deck: d, activeJob };

  return (
    <section>
      <p>
        <NavLink to="/decks">← Decks</NavLink>
      </p>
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

      <nav className="tabs" aria-label="Deck sections">
        <NavLink to="" end>
          Overview
        </NavLink>
        <NavLink to="cards">Cards</NavLink>
        <NavLink to="drafts">Drafts{d.counts.drafts > 0 ? ` (${d.counts.drafts})` : ""}</NavLink>
        <NavLink to="sources">Sources</NavLink>
        <NavLink to="settings">Settings</NavLink>
      </nav>

      <Outlet context={context} />
    </section>
  );
}

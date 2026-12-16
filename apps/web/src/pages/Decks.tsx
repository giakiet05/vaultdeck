import { useState } from "react";
import { Link, useNavigate } from "react-router";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { api } from "../api";
import { Badge, ErrorBox, Loading } from "../components/ui";
import { useT } from "../i18n";

const pct = (v: number) => `${Math.round(v * 100)}%`;

/** Deck list matching the VaultDeck mockup: 1-row header with filter + quick create, and 3-col Deck Cards grid. */
export function DecksPage() {
  const { t } = useT();
  const qc = useQueryClient();
  const nav = useNavigate();
  const decks = useQuery({ queryKey: ["decks"], queryFn: api.decks });
  const [name, setName] = useState("");
  const [filter, setFilter] = useState("");

  const create = useMutation({
    mutationFn: () => api.createDeck({ name, description: "", options: {} }),
    onSuccess: async (d) => {
      await qc.invalidateQueries({ queryKey: ["decks"] });
      void nav(`/decks/${d.id}`);
    },
  });

  const q = filter.trim().toLowerCase();
  const visible = (decks.data ?? []).filter(
    (d) => !q || d.name.toLowerCase().includes(q) || d.description.toLowerCase().includes(q),
  );

  return (
    <section className="page-stack">
      <div className="page-header decks-top-header">
        <div>
          <h1>{t("decks.title")}</h1>
          <p className="muted small" style={{ margin: "4px 0 0" }}>
            {t("decks.howToAdd")}
          </p>
        </div>

        <div className="decks-top-controls">
          <input
            type="search"
            className="toolbar-input"
            placeholder={t("decks.search")}
            value={filter}
            onChange={(e) => setFilter(e.target.value)}
            aria-label={t("decks.search")}
          />
          <form
            className="create-inline"
            onSubmit={(e) => {
              e.preventDefault();
              if (name.trim()) create.mutate();
            }}
          >
            <input
              className="toolbar-input"
              placeholder={t("decks.newName")}
              value={name}
              onChange={(e) => setName(e.target.value)}
              aria-label={t("decks.newName")}
            />
            <button type="submit" className="primary" disabled={create.isPending || !name.trim()}>
              + {t("common.create")}
            </button>
          </form>
        </div>
      </div>

      <ErrorBox error={create.error} />

      {decks.isPending ? (
        <Loading />
      ) : decks.isError ? (
        <ErrorBox error={decks.error} />
      ) : visible.length === 0 ? (
        <p className="muted">{decks.data.length === 0 ? t("dash.noDecks") : t("decks.noMatch")}</p>
      ) : (
        <div className="deck-cards-grid">
          {visible.map((d) => {
            const totalCards = d.counts.active + d.counts.stale;
            const mastery = totalCards === 0 ? 0 : d.counts.mature / totalCards;
            return (
              <article key={d.id} className="deck-card">
                <div className="deck-card-head">
                  <div className="deck-card-title-wrap">
                    <Link to={`/decks/${d.id}`} className="deck-card-title">
                      {d.name}
                    </Link>
                    <p className="deck-card-desc">{d.description || "\u00A0"}</p>
                  </div>
                  <span className="deck-card-badges">
                    {d.counts.drafts > 0 ? (
                      <Badge kind="draft">{t("badge.drafts", { n: d.counts.drafts })}</Badge>
                    ) : d.needs_sync ? (
                      <Badge kind="sync">{t("badge.needsSync")}</Badge>
                    ) : null}
                    {d.is_mock && <Badge kind="mock">{t("badge.mock")}</Badge>}
                  </span>
                </div>

                <div className="deck-card-bottom">
                  <div className="deck-card-metrics">
                    <div>
                      <span className="metric-num">{d.counts.notes}</span>
                      <span className="metric-lbl">{t("decks.colNotes")}</span>
                    </div>
                    <div>
                      <span className="metric-num">{totalCards}</span>
                      <span className="metric-lbl">{t("decks.colCards")}</span>
                    </div>
                    <div>
                      <span className={`metric-num${d.counts.due_now > 0 ? " text-warn" : " muted"}`}>{d.counts.due_now}</span>
                      <span className="metric-lbl">{t("decks.colDue")}</span>
                    </div>
                    <div>
                      <span className="metric-num text-ok">{d.counts.new}</span>
                      <span className="metric-lbl">{t("decks.colNew")}</span>
                    </div>
                  </div>

                  <div className="deck-mastery-row">
                    <div className="deck-mastery-head">
                      <span className="muted small">Mastery</span>
                      <span className="muted small">{pct(mastery)}</span>
                    </div>
                    <div className="mastery-bar">
                      <span style={{ width: pct(mastery) }} />
                    </div>
                  </div>

                  <footer className="deck-card-foot">
                    <Link to={`/review?deck=${d.id}`} className="button primary btn-sm" style={{ flex: 1 }}>
                      {d.counts.due_now > 0 ? `${t("deck.review")} (${d.counts.due_now})` : t("deck.review")}
                    </Link>
                    <Link to={`/decks/${d.id}`} className="button btn-secondary btn-sm">
                      Open
                    </Link>
                  </footer>
                </div>
              </article>
            );
          })}
        </div>
      )}
    </section>
  );
}

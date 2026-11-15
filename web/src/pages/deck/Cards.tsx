import { useState } from "react";
import { useParams, useSearchParams } from "react-router";
import { keepPreviousData, useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { api } from "../../api";
import { CardEditor } from "../../components/CardEditor";
import { Badge, ErrorBox, Loading } from "../../components/ui";
import { useT } from "../../i18n";
import { formatInterval } from "../../lib/format";
import type { Card, CardInput } from "../../types";

const PAGE = 50;

/** Card types offered in the type filter. */
const CARD_TYPES = ["basic", "cloze", "mcq", "reversed", "challenge"] as const;

/** Deck cards tab: card browser of one deck with filters, search, editing and manual card creation. */
export function DeckCards() {
  const { t } = useT();
  const { id: deck = "" } = useParams();
  const [params, setParams] = useSearchParams();
  const status = params.get("status") ?? "";
  const type = params.get("type") ?? "";
  const q = params.get("q") ?? "";
  const offset = Number(params.get("offset") ?? 0);
  const qc = useQueryClient();
  const [editing, setEditing] = useState<Card | "new" | null>(null);

  const cards = useQuery({
    queryKey: ["cards", deck, status, type, q, offset],
    queryFn: () => api.cards({ deck_id: deck, status, type, q, limit: PAGE, offset }),
    placeholderData: keepPreviousData,
  });

  /** Updates one filter and resets paging. */
  const setFilter = (k: string, v: string) => {
    const next = new URLSearchParams(params);
    if (v) next.set(k, v);
    else next.delete(k);
    if (k !== "offset") next.delete("offset");
    setParams(next);
  };

  const refresh = () => {
    setEditing(null);
    void qc.invalidateQueries({ queryKey: ["cards"] });
    void qc.invalidateQueries({ queryKey: ["deck", deck] });
    void qc.invalidateQueries({ queryKey: ["decks"] });
  };
  const save = useMutation({
    mutationFn: (input: CardInput) =>
      editing === "new" ? api.createCard(deck, input) : api.updateCard((editing as Card).id, input),
    onSuccess: refresh,
  });
  const action = useMutation({
    mutationFn: ({ c, op }: { c: Card; op: "archive" | "unarchive" | "delete" }) =>
      op === "archive" ? api.archiveCard(c.id) : op === "unarchive" ? api.unarchiveCard(c.id) : api.deleteCard(c.id),
    onSuccess: refresh,
  });

  return (
    <>
      <div className="filters">
        <select aria-label={t("cards.status")} value={status} onChange={(e) => setFilter("status", e.target.value)}>
          <option value="">{t("cards.notArchived")}</option>
          <option value="active">{t("cards.active")}</option>
          <option value="draft">{t("cards.draft")}</option>
          <option value="stale">{t("cards.stale")}</option>
          <option value="archived">{t("cards.archived")}</option>
        </select>
        <select aria-label={t("cards.type")} value={type} onChange={(e) => setFilter("type", e.target.value)}>
          <option value="">{t("cards.allTypes")}</option>
          {CARD_TYPES.map((ct) => (
            <option key={ct} value={ct}>
              {t(`type.${ct}`)}
            </option>
          ))}
        </select>
        <form
          onSubmit={(e) => {
            e.preventDefault();
            setFilter("q", String(new FormData(e.currentTarget).get("q") ?? ""));
          }}
        >
          <input name="q" type="search" placeholder={t("cards.search")} defaultValue={q} aria-label={t("cards.searchAria")} />
        </form>
        <button type="button" onClick={() => setEditing("new")}>
          {t("cards.new")}
        </button>
      </div>

      {editing && (
        <div className="panel">
          <h3>{editing === "new" ? t("cards.new") : t("cards.editTitle")}</h3>
          <CardEditor
            initial={editing === "new" ? undefined : editing}
            busy={save.isPending}
            onSave={(i) => save.mutate(i)}
            onCancel={() => setEditing(null)}
          />
          <ErrorBox error={save.error} />
        </div>
      )}
      <ErrorBox error={action.error} />

      {cards.isPending ? (
        <Loading />
      ) : cards.isError ? (
        <ErrorBox error={cards.error} />
      ) : (
        <>
          <p className="muted small">{t("cards.total", { n: cards.data.total })}</p>
          <table className="table cards-table">
            <thead>
              <tr>
                <th>{t("cards.colFront")}</th>
                <th>{t("cards.colType")}</th>
                <th>{t("cards.colStatus")}</th>
                <th>{t("cards.colDue")}</th>
                <th />
              </tr>
            </thead>
            <tbody>
              {cards.data.cards.map((c) => (
                <tr key={c.id}>
                  <td className="clip" title={c.front}>
                    {c.front}
                    {c.note_path && <div className="muted small">{c.note_path}</div>}
                  </td>
                  <td>
                    <Badge kind={c.type}>{t(`type.${c.type}`)}</Badge>
                  </td>
                  <td>
                    <Badge kind={c.status}>{t(`status.${c.status}`)}</Badge>
                  </td>
                  <td>{c.status === "active" || c.status === "stale" ? (c.schedule.state === 0 ? t("cards.dueNew") : formatInterval(c.schedule.due, new Date(), t)) : "–"}</td>
                  <td className="row">
                    <button type="button" className="small" onClick={() => setEditing(c)}>
                      {t("common.edit")}
                    </button>
                    {c.status === "archived" ? (
                      <button type="button" className="small" onClick={() => action.mutate({ c, op: "unarchive" })}>
                        {t("cards.restore")}
                      </button>
                    ) : (
                      c.status !== "draft" && (
                        <button type="button" className="small" onClick={() => action.mutate({ c, op: "archive" })}>
                          {t("cards.archive")}
                        </button>
                      )
                    )}
                    <button
                      type="button"
                      className="small danger-text"
                      onClick={() => confirm(t("cards.confirmDelete")) && action.mutate({ c, op: "delete" })}
                    >
                      {t("common.delete")}
                    </button>
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
          <div className="row">
            <button type="button" disabled={offset === 0} onClick={() => setFilter("offset", String(Math.max(0, offset - PAGE)))}>
              {t("common.previous")}
            </button>
            <button type="button" disabled={offset + PAGE >= cards.data.total} onClick={() => setFilter("offset", String(offset + PAGE))}>
              {t("common.next")}
            </button>
          </div>
        </>
      )}
    </>
  );
}

import { useState } from "react";
import { useParams, useSearchParams } from "react-router";
import { keepPreviousData, useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { api } from "../../api";
import { CardEditor } from "../../components/CardEditor";
import { ConfirmModal } from "../../components/ConfirmModal";
import { IconClose, IconFile, IconVault } from "../../components/Icons";
import { Badge, ErrorBox, Loading } from "../../components/ui";
import { useT } from "../../i18n";
import { formatInterval, parseCloze } from "../../lib/format";
import { Markdown } from "../../lib/markdown";
import type { Card, CardInput } from "../../types";

const PAGE = 50;

/** Card types offered in the type filter. */
const CARD_TYPES = ["basic", "cloze", "mcq", "reversed", "challenge"] as const;

/** Reports whether the viewport uses modal details instead of the desktop side inspector. */
function isNarrowViewport(): boolean {
  return typeof window !== "undefined" && window.innerWidth < 1024;
}

/**
 * Deck cards tab: split Master-Detail view on desktop (compact table + right inspector/editor)
 * and modal detail fallback ONLY on narrow screens (<1024px).
 */
export function DeckCards() {
  const { t } = useT();
  const { id: deck = "" } = useParams();
  const [params, setParams] = useSearchParams();
  const status = params.get("status") ?? "";
  const type = params.get("type") ?? "";
  const q = params.get("q") ?? "";
  const offset = Number(params.get("offset") ?? 0);
  const qc = useQueryClient();

  const [selectedId, setSelectedId] = useState<string | null>(null);
  const [editing, setEditing] = useState<Card | "new" | null>(null);
  const [mobileModalOpen, setMobileModalOpen] = useState(false);
  const [confirmDelete, setConfirmDelete] = useState<Card | null>(null);

  const cards = useQuery({
    queryKey: ["cards", deck, status, type, q, offset],
    queryFn: () => api.cards({ deck_id: deck, status, type, q, limit: PAGE, offset }),
    placeholderData: keepPreviousData,
  });

  const setFilter = (k: string, v: string) => {
    const next = new URLSearchParams(params);
    if (v) next.set(k, v);
    else next.delete(k);
    if (k !== "offset") next.delete("offset");
    setParams(next);
  };

  const refresh = () => {
    setEditing(null);
    setConfirmDelete(null);
    void qc.invalidateQueries({ queryKey: ["cards"] });
    void qc.invalidateQueries({ queryKey: ["deck", deck] });
    void qc.invalidateQueries({ queryKey: ["decks"] });
  };

  const save = useMutation({
    mutationFn: (input: CardInput) =>
      editing === "new" ? api.createCard(deck, input) : api.updateCard((editing as Card).id, input),
    onSuccess: (saved) => {
      setSelectedId(saved.id);
      refresh();
    },
  });

  const action = useMutation({
    mutationFn: ({ c, op }: { c: Card; op: "archive" | "unarchive" | "delete" }) =>
      op === "archive" ? api.archiveCard(c.id) : op === "unarchive" ? api.unarchiveCard(c.id) : api.deleteCard(c.id),
    onSuccess: (_data, vars) => {
      if (vars.op === "delete") {
        setSelectedId(null);
        setMobileModalOpen(false);
      }
      refresh();
    },
  });

  const list = cards.data?.cards ?? [];
  const activeCard = list.find((c) => c.id === selectedId) ?? list[0] ?? null;

  const inspectorBody = editing ? (
    <div className="inspector-content">
      <div className="inspector-head">
        <h3>{editing === "new" ? t("cards.new") : t("cards.editTitle")}</h3>
      </div>
      <CardEditor
        initial={editing === "new" ? undefined : editing}
        busy={save.isPending}
        onSave={(i) => save.mutate(i)}
        onCancel={() => {
          setEditing(null);
          if (editing === "new") setMobileModalOpen(false);
        }}
      />
      <ErrorBox error={save.error} />
    </div>
  ) : activeCard ? (
    <CardInspector
      card={activeCard}
      busy={action.isPending}
      onEdit={() => setEditing(activeCard)}
      onArchive={() => action.mutate({ c: activeCard, op: activeCard.status === "archived" ? "unarchive" : "archive" })}
      onDelete={() => setConfirmDelete(activeCard)}
    />
  ) : (
    <p className="muted small inspector-empty">{t("cards.selectHint")}</p>
  );

  return (
    <div className="page-stack">
      <div className="filters">
        <form
          className="filter-search"
          onSubmit={(e) => {
            e.preventDefault();
            setFilter("q", String(new FormData(e.currentTarget).get("q") ?? ""));
          }}
        >
          <input name="q" type="search" placeholder={t("cards.search")} defaultValue={q} aria-label={t("cards.searchAria")} />
        </form>
        <select aria-label={t("cards.type")} value={type} onChange={(e) => setFilter("type", e.target.value)}>
          <option value="">{t("cards.allTypes")}</option>
          {CARD_TYPES.map((ct) => (
            <option key={ct} value={ct}>
              {t(`type.${ct}`)}
            </option>
          ))}
        </select>
        <select aria-label={t("cards.status")} value={status} onChange={(e) => setFilter("status", e.target.value)}>
          <option value="">{t("cards.notArchived")}</option>
          <option value="active">{t("cards.active")}</option>
          <option value="draft">{t("cards.draft")}</option>
          <option value="stale">{t("cards.stale")}</option>
          <option value="archived">{t("cards.archived")}</option>
        </select>
        <button
          type="button"
          className="primary"
          onClick={() => {
            setEditing("new");
            if (isNarrowViewport()) setMobileModalOpen(true);
          }}
        >
          + {t("cards.new")}
        </button>
      </div>

      <ErrorBox error={action.error} />

      {cards.isPending ? (
        <Loading />
      ) : cards.isError ? (
        <ErrorBox error={cards.error} />
      ) : (
        <>
          <p className="muted small" style={{ margin: 0 }}>
            {t("cards.total", { n: cards.data.total })}
          </p>

          <div className="master-detail">
            <div className="master-pane">
              <div className="panel-card table-card">
                <div className="table-wrap">
                  <table className="table cards-table">
                    <thead>
                      <tr>
                        <th>{t("cards.colType")}</th>
                        <th>{t("cards.colFront")}</th>
                        <th>{t("cards.colStatus")}</th>
                        <th style={{ textAlign: "right" }}>{t("cards.colDue")}</th>
                      </tr>
                    </thead>
                    <tbody>
                      {list.length === 0 ? (
                        <tr>
                          <td colSpan={4} className="muted small" style={{ textAlign: "center", padding: "2rem" }}>
                            {t("cards.noCards")}
                          </td>
                        </tr>
                      ) : (
                        list.map((c) => {
                          const isSelected = activeCard?.id === c.id && editing !== "new";
                          return (
                            <tr
                              key={c.id}
                              className={`card-row${isSelected ? " is-selected" : ""}`}
                              onClick={() => {
                                setSelectedId(c.id);
                                setEditing(null);
                                if (isNarrowViewport()) setMobileModalOpen(true);
                              }}
                            >
                              <td>
                                <Badge kind={c.type}>{t(`type.${c.type}`)}</Badge>
                              </td>
                              <td className="question-cell">{c.front}</td>
                              <td>
                                <Badge kind={c.status}>{t(`status.${c.status}`)}</Badge>
                              </td>
                              <td className="due-cell" style={{ textAlign: "right" }}>
                                {c.status === "active" || c.status === "stale"
                                  ? c.schedule.state === 0
                                    ? t("cards.dueNew")
                                    : formatInterval(c.schedule.due, new Date(), t)
                                  : "–"}
                              </td>
                            </tr>
                          );
                        })
                      )}
                    </tbody>
                  </table>
                </div>
              </div>

              {(offset > 0 || offset + PAGE < cards.data.total) && (
                <div className="row pagination-row">
                  <button
                    type="button"
                    className="btn-secondary btn-sm"
                    disabled={offset === 0}
                    onClick={() => setFilter("offset", String(Math.max(0, offset - PAGE)))}
                  >
                    {t("common.previous")}
                  </button>
                  <button
                    type="button"
                    className="btn-secondary btn-sm"
                    disabled={offset + PAGE >= cards.data.total}
                    onClick={() => setFilter("offset", String(offset + PAGE))}
                  >
                    {t("common.next")}
                  </button>
                </div>
              )}
            </div>

            <aside className="detail-pane desktop-only-pane">
              <div className="panel-card inspector-card">{inspectorBody}</div>
            </aside>
          </div>

          {mobileModalOpen && (
            <div
              className="modal-backdrop mobile-detail-backdrop"
              onClick={(e) => {
                if (e.target === e.currentTarget) {
                  setMobileModalOpen(false);
                  setEditing(null);
                }
              }}
            >
              <div className="modal-dialog modal-lg" role="dialog" aria-modal="true" aria-label={t("cards.details")}>
                <header className="modal-head">
                  <h3>{editing === "new" ? t("cards.new") : t("cards.details")}</h3>
                  <button
                    type="button"
                    className="btn-secondary btn-sm"
                    onClick={() => {
                      setMobileModalOpen(false);
                      setEditing(null);
                    }}
                  >
                    <IconClose width={14} height={14} /> {t("common.close")}
                  </button>
                </header>
                <div className="modal-scroll">{inspectorBody}</div>
              </div>
            </div>
          )}
        </>
      )}

      <ConfirmModal
        open={confirmDelete !== null}
        title={t("common.delete")}
        message={t("cards.confirmDelete")}
        confirmLabel={t("common.delete")}
        busy={action.isPending}
        onCancel={() => setConfirmDelete(null)}
        onConfirm={() => {
          if (confirmDelete) action.mutate({ c: confirmDelete, op: "delete" });
        }}
      />
    </div>
  );
}

/** Compact Source Evidence card matching the VaultDeck mockup (file + subfolder left, vault badge right). */
export function SourceEvidenceCard({ vaultName, notePath }: { vaultName?: string | null; notePath?: string | null }) {
  const { t } = useT();
  if (!notePath) {
    return <div className="muted small evidence-empty">Manual card (no linked note)</div>;
  }
  const parts = notePath.split("/");
  const fileName = parts.pop() ?? notePath;
  const dirPath = parts.join(" / ");
  return (
    <details open className="evidence-details">
      <summary className="zone-label evidence-summary">Source evidence (1)</summary>
      <div className="evidence-card">
        <div className="evidence-row">
          <div className="evidence-file-col">
            <div className="evidence-file-name">
              <IconFile width={14} height={14} className="tree-file-icon" />
              <span>{fileName}</span>
            </div>
            {dirPath && <div className="evidence-dir-path">{dirPath}</div>}
          </div>
          {vaultName && (
            <span className="vault-tag sm">
              <IconVault width={12} height={12} />
              <span>{vaultName}</span>
            </span>
          )}
        </div>
        <p className="sr-only">{t("face.source", { path: notePath })}</p>
      </div>
    </details>
  );
}

/** Read-only card preview inside the right inspector / mobile modal. */
function CardInspector({
  card,
  busy,
  onEdit,
  onArchive,
  onDelete,
}: {
  card: Card;
  busy: boolean;
  onEdit: () => void;
  onArchive: () => void;
  onDelete: () => void;
}) {
  const { t } = useT();
  const backHeading =
    card.type === "challenge"
      ? t("face.reference")
      : card.type === "cloze" || card.type === "mcq"
        ? t("cards.explanation")
        : t("editor.answer");

  return (
    <div className="inspector-content">
      <div className="inspector-head">
        <div className="inspector-badges">
          <Badge kind={card.type}>{t(`type.${card.type}`)}</Badge>
          <Badge kind={card.status}>{t(`status.${card.status}`)}</Badge>
        </div>
        <div className="inspector-actions">
          <button type="button" className="primary btn-sm" disabled={busy} onClick={onEdit}>
            {t("common.edit")}
          </button>
          {card.status !== "draft" && (
            <button type="button" className="btn-secondary btn-sm" disabled={busy} onClick={onArchive}>
              {card.status === "archived" ? t("cards.restore") : t("cards.archive")}
            </button>
          )}
          <button type="button" className="btn-danger btn-sm" disabled={busy} onClick={onDelete}>
            {t("common.delete")}
          </button>
        </div>
      </div>

      <div className="inspector-block">
        <div className="zone-label">{card.type === "cloze" ? "Cloze prompt" : t("editor.question")}</div>
        {card.type === "cloze" ? (
          <p className="cloze inspector-q">
            {parseCloze(card.front).map((p, i) =>
              p.hidden ? (
                <span key={i} className="cloze-answer">
                  {p.text}
                </span>
              ) : (
                <span key={i}>{p.text}</span>
              ),
            )}
          </p>
        ) : (
          <div className="inspector-q">
            <Markdown text={card.front} />
          </div>
        )}
      </div>

      {card.type === "mcq" && (card.data.options ?? []).length > 0 && (
        <div className="inspector-block">
          <div className="zone-label">MCQ Options</div>
          <ol className="inspector-mcq">
            {(card.data.options ?? []).map((opt, i) => {
              const isCorrect = i === card.data.answer_index;
              return (
                <li key={i} className={isCorrect ? "is-correct" : ""}>
                  <span>
                    <strong className="mcq-key">{String.fromCharCode(65 + i)}.</strong> {opt}
                  </span>
                  {isCorrect && <span className="mcq-correct-mark">✓ Correct</span>}
                </li>
              );
            })}
          </ol>
        </div>
      )}

      {card.type === "challenge" && (card.data.rubric ?? []).length > 0 && (
        <div className="inspector-block">
          <div className="zone-label">{t("face.keyPoints")}</div>
          <ul className="inspector-rubric">
            {(card.data.rubric ?? []).map((pt, i) => (
              <li key={i}>{pt}</li>
            ))}
          </ul>
        </div>
      )}

      {card.back.trim() !== "" && (
        <div className="inspector-answer-box">
          <div className="face-label">{backHeading}</div>
          <Markdown text={card.back} />
        </div>
      )}

      <div className="inspector-fsrs">
        <div>
          <span className="muted small">{t("cards.nextDue")}</span>
          <strong>
            {card.status === "active" || card.status === "stale"
              ? card.schedule.state === 0
                ? t("cards.dueNew")
                : formatInterval(card.schedule.due, new Date(), t)
              : "–"}
          </strong>
        </div>
        <div>
          <span className="muted small">{t("cards.stability")}</span>
          <strong>{card.schedule.stability > 0 ? `${card.schedule.stability.toFixed(1)}d` : "–"}</strong>
        </div>
        <div>
          <span className="muted small">{t("cards.repsLapses")}</span>
          <strong>
            {card.schedule.reps} / {card.schedule.lapses}
          </strong>
        </div>
      </div>

      <SourceEvidenceCard vaultName={card.vault_name} notePath={card.note_path} />

      {card.tags.length > 0 && (
        <div className="tag-list">
          {card.tags.map((tag) => (
            <span key={tag} className="pill badge-unchanged">
              #{tag}
            </span>
          ))}
        </div>
      )}
    </div>
  );
}

import { useState } from "react";
import { useParams } from "react-router";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { api } from "../../api";
import { CardEditor } from "../../components/CardEditor";
import { ConfirmModal } from "../../components/ConfirmModal";
import { IconClose } from "../../components/Icons";
import { Badge, ErrorBox, Loading } from "../../components/ui";
import { useT } from "../../i18n";
import { parseCloze } from "../../lib/format";
import { Markdown } from "../../lib/markdown";
import type { Card, CardInput } from "../../types";
import { SourceEvidenceCard } from "./Cards";

/** Reports whether the viewport uses modal details instead of the desktop side inspector. */
function isNarrowViewport(): boolean {
  return typeof window !== "undefined" && window.innerWidth < 1024;
}

/**
 * Deck drafts tab: table + right inspector/modal matching the Cards tab and VaultDeck mockup,
 * with green Approve all, red Reject all (with confirm modal) and inline editing.
 */
export function DeckDrafts() {
  const { t } = useT();
  const { id = "" } = useParams();
  const qc = useQueryClient();
  const drafts = useQuery({
    queryKey: ["drafts", id],
    queryFn: () => api.cards({ deck_id: id, status: "draft", limit: 500 }),
  });

  const [selectedId, setSelectedId] = useState<string | null>(null);
  const [editing, setEditing] = useState(false);
  const [mobileModalOpen, setMobileModalOpen] = useState(false);
  const [confirmRejectAll, setConfirmRejectAll] = useState(false);
  const [confirmRejectOne, setConfirmRejectOne] = useState<Card | null>(null);

  const refresh = () => {
    setEditing(false);
    setConfirmRejectAll(false);
    setConfirmRejectOne(null);
    void qc.invalidateQueries({ queryKey: ["drafts", id] });
    void qc.invalidateQueries({ queryKey: ["deck", id] });
    void qc.invalidateQueries({ queryKey: ["decks"] });
    void qc.invalidateQueries({ queryKey: ["stats"] });
  };

  const approve = useMutation({ mutationFn: (ids?: string[]) => api.approveDrafts(id, ids), onSuccess: refresh });
  const reject = useMutation({ mutationFn: (ids?: string[]) => api.rejectDrafts(id, ids), onSuccess: refresh });
  const save = useMutation({
    mutationFn: ({ cardId, input }: { cardId: string; input: CardInput }) => api.updateCard(cardId, input),
    onSuccess: refresh,
  });
  const regen = useMutation({ mutationFn: (cardId: string) => api.regenerateCard(cardId), onSuccess: refresh });
  const delOne = useMutation({
    mutationFn: (cardId: string) => api.deleteCard(cardId),
    onSuccess: () => {
      setSelectedId(null);
      setMobileModalOpen(false);
      refresh();
    },
  });

  if (drafts.isPending) return <Loading what={t("drafts.loading")} />;
  if (drafts.isError) return <ErrorBox error={drafts.error} />;
  const cards = drafts.data.cards;
  const activeCard = cards.find((c) => c.id === selectedId) ?? cards[0] ?? null;
  const busy = approve.isPending || reject.isPending || save.isPending || regen.isPending || delOne.isPending;

  const inspectorBody = activeCard ? (
    editing ? (
      <div className="inspector-content">
        <div className="inspector-head">
          <h3>{t("cards.editTitle")}</h3>
        </div>
        <CardEditor
          initial={activeCard}
          busy={save.isPending}
          onSave={(input) => save.mutate({ cardId: activeCard.id, input })}
          onCancel={() => setEditing(false)}
        />
        <ErrorBox error={save.error} />
      </div>
    ) : (
      <div className="inspector-content">
        <div className="inspector-head">
          <div className="inspector-badges">
            <Badge kind={activeCard.type}>{t(`type.${activeCard.type}`)}</Badge>
            <Badge kind="draft">{t("status.draft")}</Badge>
            {activeCard.data.reversed && <Badge kind="unchanged">{t("drafts.reverseSide")}</Badge>}
          </div>
          <div className="inspector-actions">
            <button type="button" className="primary btn-sm" disabled={busy} onClick={() => setEditing(true)}>
              {t("common.edit")}
            </button>
            <button type="button" className="btn-secondary btn-sm" disabled={busy} onClick={() => regen.mutate(activeCard.id)}>
              {regen.isPending ? t("drafts.regenerating") : t("drafts.regenerate")}
            </button>
          </div>
        </div>

        <div className="inspector-block">
          <div className="zone-label">{activeCard.type === "cloze" ? "Cloze prompt" : t("editor.question")}</div>
          {activeCard.type === "cloze" ? (
            <p className="cloze inspector-q">
              {parseCloze(activeCard.front).map((p, i) =>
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
              <Markdown text={activeCard.front} />
            </div>
          )}
        </div>

        {activeCard.type === "mcq" && (activeCard.data.options ?? []).length > 0 && (
          <div className="inspector-block">
            <div className="zone-label">MCQ Options</div>
            <ol className="inspector-mcq">
              {(activeCard.data.options ?? []).map((opt, i) => {
                const isCorrect = i === activeCard.data.answer_index;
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

        {activeCard.type === "challenge" && (activeCard.data.rubric ?? []).length > 0 && (
          <div className="inspector-block">
            <div className="zone-label">{t("face.keyPoints")}</div>
            <ul className="inspector-rubric">
              {(activeCard.data.rubric ?? []).map((pt, i) => (
                <li key={i}>{pt}</li>
              ))}
            </ul>
          </div>
        )}

        {activeCard.back.trim() !== "" && (
          <div className="inspector-answer-box">
            <div className="face-label">
              {activeCard.type === "challenge"
                ? t("face.reference")
                : activeCard.type === "cloze" || activeCard.type === "mcq"
                  ? t("cards.explanation")
                  : t("editor.answer")}
            </div>
            <Markdown text={activeCard.back} />
          </div>
        )}

        <SourceEvidenceCard vaultName={activeCard.vault_name} notePath={activeCard.note_path} />

        {activeCard.tags.length > 0 && (
          <div className="tag-list">
            {activeCard.tags.map((tag) => (
              <span key={tag} className="pill badge-unchanged">
                #{tag}
              </span>
            ))}
          </div>
        )}

        <div className="draft-inspector-foot">
          <button type="button" className="btn-danger" disabled={busy} onClick={() => setConfirmRejectOne(activeCard)}>
            {t("drafts.reject")}
          </button>
          <button type="button" className="btn-success" disabled={busy} onClick={() => approve.mutate([activeCard.id])}>
            {t("drafts.approve")}
          </button>
        </div>
      </div>
    )
  ) : (
    <p className="muted small inspector-empty">{t("drafts.selectHint")}</p>
  );

  return (
    <div className="page-stack">
      <div className="panel-card drafts-banner">
        <div>
          <strong>{t("drafts.title", { n: cards.length })}</strong>
          {approve.data && (
            <span className="ok small" style={{ marginLeft: "0.75rem" }}>
              {approve.data.archived > 0
                ? t("drafts.approvedArchived", { n: approve.data.approved, archived: approve.data.archived })
                : t("drafts.approved", { n: approve.data.approved })}
            </span>
          )}
        </div>
        {cards.length > 0 && (
          <div className="header-actions">
            <button type="button" className="btn-success btn-sm" disabled={busy} onClick={() => approve.mutate(undefined)}>
              {t("drafts.approveAll")}
            </button>
            <button type="button" className="btn-danger btn-sm" disabled={busy} onClick={() => setConfirmRejectAll(true)}>
              {t("drafts.rejectAll")}
            </button>
          </div>
        )}
      </div>

      <ErrorBox error={approve.error ?? reject.error ?? regen.error ?? delOne.error} />

      {cards.length === 0 ? (
        <p className="muted">{t("drafts.empty")}</p>
      ) : (
        <>
          <div className="master-detail">
            <div className="master-pane">
              <div className="panel-card table-card">
                <div className="table-wrap">
                  <table className="table cards-table">
                    <thead>
                      <tr>
                        <th>{t("cards.colType")}</th>
                        <th>{t("cards.colFront")}</th>
                        <th style={{ textAlign: "right" }}>Actions</th>
                      </tr>
                    </thead>
                    <tbody>
                      {cards.map((c) => {
                        const isSelected = activeCard?.id === c.id;
                        return (
                          <tr
                            key={c.id}
                            className={`card-row${isSelected ? " is-selected" : ""}`}
                            onClick={() => {
                              setSelectedId(c.id);
                              setEditing(false);
                              if (isNarrowViewport()) setMobileModalOpen(true);
                            }}
                          >
                            <td>
                              <Badge kind={c.type}>{t(`type.${c.type}`)}</Badge>
                            </td>
                            <td className="question-cell">
                              <div>{c.front}</div>
                              {c.note_path && <div className="muted small" style={{ marginTop: "3px" }}>{c.note_path.split("/").pop()}</div>}
                            </td>
                            <td className="actions-cell" style={{ textAlign: "right" }} onClick={(e) => e.stopPropagation()}>
                              <div className="row-actions">
                                <button
                                  type="button"
                                  className="btn-success btn-sm"
                                  disabled={busy}
                                  onClick={() => approve.mutate([c.id])}
                                >
                                  {t("drafts.approve")}
                                </button>
                                <button
                                  type="button"
                                  className="btn-danger btn-sm"
                                  disabled={busy}
                                  onClick={() => setConfirmRejectOne(c)}
                                >
                                  {t("drafts.reject")}
                                </button>
                              </div>
                            </td>
                          </tr>
                        );
                      })}
                    </tbody>
                  </table>
                </div>
              </div>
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
                  setEditing(false);
                }
              }}
            >
              <div className="modal-dialog modal-lg" role="dialog" aria-modal="true" aria-label={t("drafts.details")}>
                <header className="modal-head">
                  <h3>{t("drafts.details")}</h3>
                  <button
                    type="button"
                    className="btn-secondary btn-sm"
                    onClick={() => {
                      setMobileModalOpen(false);
                      setEditing(false);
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
        open={confirmRejectAll}
        title={t("drafts.rejectAll")}
        message={t("drafts.confirmRejectAll")}
        confirmLabel={t("drafts.rejectAll")}
        busy={reject.isPending}
        onCancel={() => setConfirmRejectAll(false)}
        onConfirm={() => reject.mutate(undefined)}
      />

      <ConfirmModal
        open={confirmRejectOne !== null}
        title={t("drafts.reject")}
        message={t("drafts.confirmReject")}
        confirmLabel={t("drafts.reject")}
        busy={delOne.isPending}
        onCancel={() => setConfirmRejectOne(null)}
        onConfirm={() => {
          if (confirmRejectOne) delOne.mutate(confirmRejectOne.id);
        }}
      />
    </div>
  );
}

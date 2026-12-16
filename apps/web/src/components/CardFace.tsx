import { useState } from "react";
import { useT } from "../i18n";
import { IconFile } from "./Icons";
import { Markdown } from "../lib/markdown";
import { parseCloze } from "../lib/format";
import type { Card } from "../types";

/** Props of CardFace. */
export interface CardFaceProps {
  card: Card;
  /** Question text to show (a variation may replace card.front). */
  front?: string;
  /** Whether the answer side is visible. */
  revealed: boolean;
  /** Show tap-to-reveal hint bar inside the card shell when unrevealed. */
  tapHint?: string;
  /** Called when an MCQ option is picked (the face reveals itself). */
  onPick?: (index: number) => void;
  /** Header context shown in review: deck name; omit to hide the header. */
  meta?: { deckName?: string };
}

/**
 * Renders a card for review or preview matching the VaultDeck mockup:
 * Header bar -> Question zone -> optional dashed tap hint -> tinted Answer zone with green left bar -> Source footer with vault & tags.
 */
export function CardFace({ card, front, revealed, tapHint, onPick, meta }: CardFaceProps) {
  const { t } = useT();
  const [picked, setPicked] = useState<number | null>(null);
  const question = front ?? card.front;
  const st = card.schedule.state;
  const state = st === 0 || st === 1 || st === 2 || st === 3 ? t(`fsrs.${st}`) : "";

  const backLabel =
    card.type === "challenge"
      ? t("face.reference")
      : card.type === "cloze" || card.type === "mcq"
        ? t("cards.explanation")
        : t("editor.answer");

  return (
    <article className={`card-face type-${card.type}${revealed ? " is-revealed" : ""}`} aria-live="polite">
      {meta && (
        <header className="card-meta">
          <div className="card-meta-left">
            <span className={`card-type type-${card.type}`}>{t(`type.${card.type}`)}</span>
            {meta.deckName && (
              <>
                <span aria-hidden="true">·</span>
                <span className="card-deck">{meta.deckName}</span>
              </>
            )}
          </div>
          {state && <span className={`card-state state-${card.schedule.state}`}>{state}</span>}
        </header>
      )}

      <div className="card-zone card-front">
        <div className="zone-label">
          {card.type === "cloze" ? "Fill in the blanks" : card.type === "mcq" ? "Multiple choice" : card.type === "challenge" ? "Open challenge" : t("editor.question")}
        </div>
        {card.type === "cloze" ? <Cloze text={card.front} revealed={revealed} /> : <Markdown text={question} />}

        {card.type === "mcq" && (
          <ol className="mcq-options">
            {(card.data.options ?? []).map((opt, i) => {
              const correct = i === card.data.answer_index;
              const cls = revealed ? (correct ? "correct" : picked === i ? "wrong" : "dim") : "";
              return (
                <li key={i}>
                  <button
                    type="button"
                    className={`mcq-option ${cls}`}
                    disabled={revealed}
                    onClick={() => {
                      setPicked(i);
                      onPick?.(i);
                    }}
                  >
                    <span className="mcq-key-box">{String.fromCharCode(65 + i)}</span>
                    <span>{opt}</span>
                  </button>
                </li>
              );
            })}
          </ol>
        )}
      </div>

      {!revealed && tapHint && <div className="card-tap-hint">{tapHint}</div>}

      {revealed && (card.back.trim() !== "" || (card.type === "challenge" && (card.data.rubric ?? []).length > 0)) && (
        <div className="card-zone card-back">
          {card.back.trim() !== "" && (
            <div className="answer-section">
              <div>
                <span className={`answer-tag${card.type === "challenge" ? " is-accent" : ""}`}>{backLabel}</span>
              </div>
              <div className={`answer-prose${card.type === "challenge" ? " is-accent" : ""}`}>
                <Markdown text={card.back} />
              </div>
            </div>
          )}

          {card.type === "challenge" && (card.data.rubric ?? []).length > 0 && (
            <div className="card-rubric">
              <h4 className="face-label">{t("face.keyPoints")}</h4>
              <ul>
                {(card.data.rubric ?? []).map((p, i) => (
                  <li key={i}>{p}</li>
                ))}
              </ul>
            </div>
          )}
        </div>
      )}

      {revealed && (card.note_path || card.tags.length > 0) && (
        <footer className="card-source-foot">
          {card.note_path && (
            <div className="card-source-left">
              <IconFile width={14} height={14} className="tree-folder-icon" />
              {card.vault_name && (
                <>
                  <span className="card-source-vault">{card.vault_name}</span>
                  <span aria-hidden="true">/</span>
                </>
              )}
              <span className="card-source-path">{card.note_path}</span>
              <span className="sr-only">{t("face.source", { path: card.note_path })}</span>
            </div>
          )}
          {card.tags.length > 0 && (
            <div className="tag-list">
              {card.tags.map((tag) => (
                <span key={tag} className="pill badge-unchanged">
                  #{tag}
                </span>
              ))}
            </div>
          )}
        </footer>
      )}
    </article>
  );
}

/** Renders cloze text with deletions hidden or highlighted. */
function Cloze({ text, revealed }: { text: string; revealed: boolean }) {
  return (
    <p className="cloze">
      {parseCloze(text).map((p, i) =>
        p.hidden ? (
          <span key={i} className={revealed ? "cloze-answer" : "cloze-blank"}>
            {revealed ? p.text : "[…]"}
          </span>
        ) : (
          <span key={i}>{p.text}</span>
        ),
      )}
    </p>
  );
}

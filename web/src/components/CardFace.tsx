import { useState } from "react";
import { Markdown } from "../lib/markdown";
import { obsidianLink, parseCloze } from "../lib/format";
import type { Card } from "../types";

/** Props of CardFace. */
export interface CardFaceProps {
  card: Card;
  /** Question text to show (a variation may replace card.front). */
  front?: string;
  /** Whether the answer side is visible. */
  revealed: boolean;
  /** Called when an MCQ option is picked (the face reveals itself). */
  onPick?: (index: number) => void;
}

/**
 * Renders a card for review or preview: basic/reversed show front then back,
 * cloze hides its {{deletions}} until revealed, MCQ shows choosable options and
 * marks the correct one once answered.
 */
export function CardFace({ card, front, revealed, onPick }: CardFaceProps) {
  const [picked, setPicked] = useState<number | null>(null);
  const question = front ?? card.front;

  return (
    <article className={`card-face type-${card.type}`} aria-live="polite">
      <div className="card-front">
        {card.type === "cloze" ? <Cloze text={card.front} revealed={revealed} /> : <Markdown text={question} />}
      </div>

      {card.type === "mcq" && (
        <ol className="mcq-options">
          {(card.data.options ?? []).map((opt, i) => {
            const correct = i === card.data.answer_index;
            const cls = revealed ? (correct ? "correct" : picked === i ? "wrong" : "") : "";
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
                  <span className="mcq-key">{String.fromCharCode(65 + i)}</span> {opt}
                </button>
              </li>
            );
          })}
        </ol>
      )}

      {revealed && card.back.trim() !== "" && (
        <div className="card-back">
          <Markdown text={card.back} />
        </div>
      )}

      {revealed && card.note_path && card.vault_name && (
        <a className="source-link" href={obsidianLink(card.vault_name, card.note_path)}>
          Open source note: {card.note_path}
        </a>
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

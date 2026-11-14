import { useState } from "react";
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
  /** Called when an MCQ option is picked (the face reveals itself). */
  onPick?: (index: number) => void;
  /** Header context shown in review: deck name; omit to hide the header. */
  meta?: { deckName?: string };
}

/** Display names of card types. */
const TYPE_LABELS: Record<Card["type"], string> = {
  basic: "Basic",
  cloze: "Cloze",
  mcq: "Multiple choice",
  reversed: "Reversed",
  challenge: "Challenge",
};

/** Display names of FSRS states (0 new, 1 learning, 2 review, 3 relearning). */
const STATE_LABELS = ["New", "Learning", "Review", "Relearning"];

/**
 * Renders a card for review or preview: basic/reversed show front then back,
 * cloze hides its {{deletions}} until revealed, MCQ shows choosable options and
 * marks the correct one once answered, challenge reveals its reference answer
 * and key points.
 */
export function CardFace({ card, front, revealed, onPick, meta }: CardFaceProps) {
  const [picked, setPicked] = useState<number | null>(null);
  const question = front ?? card.front;
  const state = STATE_LABELS[card.schedule.state] ?? "";

  return (
    <article className={`card-face type-${card.type}${revealed ? " is-revealed" : ""}`} aria-live="polite">
      {meta && (
        <header className="card-meta">
          <span className={`card-type type-${card.type}`}>{TYPE_LABELS[card.type]}</span>
          {meta.deckName && <span className="card-deck">{meta.deckName}</span>}
          {state && <span className={`card-state state-${card.schedule.state}`}>{state}</span>}
        </header>
      )}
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
          {card.type === "challenge" && <h4 className="face-label">Reference answer</h4>}
          <Markdown text={card.back} />
        </div>
      )}

      {revealed && card.type === "challenge" && (card.data.rubric ?? []).length > 0 && (
        <div className="card-rubric">
          <h4 className="face-label">Key points</h4>
          <ul>
            {(card.data.rubric ?? []).map((p, i) => (
              <li key={i}>{p}</li>
            ))}
          </ul>
        </div>
      )}

      {revealed && card.note_path && <p className="source-note">Source note: {card.note_path}</p>}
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

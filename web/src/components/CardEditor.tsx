import { useState } from "react";
import type { Card, CardInput, CardType } from "../types";

/** Props of CardEditor. */
export interface CardEditorProps {
  /** Card being edited, or undefined for a new card. */
  initial?: Card;
  /** Saves the input; errors are shown by the caller. */
  onSave: (input: CardInput) => Promise<void> | void;
  onCancel: () => void;
  busy?: boolean;
}

/** Splits a textarea into trimmed, non-empty lines. */
function lines(text: string): string[] {
  return text
    .split("\n")
    .map((o) => o.trim())
    .filter((o) => o !== "");
}

/**
 * Converts editor state into the API input, deriving type-specific fields.
 *
 * @param s editor state; options and rubric hold one entry per line.
 */
export function toInput(s: {
  type: CardType;
  front: string;
  back: string;
  options: string;
  answer: number;
  rubric: string;
  tags: string;
}): CardInput {
  return {
    type: s.type,
    front: s.front,
    back: s.back,
    data:
      s.type === "mcq"
        ? { options: lines(s.options), answer_index: s.answer }
        : s.type === "challenge"
          ? { rubric: lines(s.rubric) }
          : {},
    tags: s.tags
      .split(",")
      .map((t) => t.trim())
      .filter((t) => t !== ""),
  };
}

/** Form for creating or editing a card. */
export function CardEditor({ initial, onSave, onCancel, busy }: CardEditorProps) {
  const [type, setType] = useState<CardType>(initial?.type ?? "basic");
  const [front, setFront] = useState(initial?.front ?? "");
  const [back, setBack] = useState(initial?.back ?? "");
  const [options, setOptions] = useState((initial?.data.options ?? []).join("\n"));
  const [answer, setAnswer] = useState(initial?.data.answer_index ?? 0);
  const [rubric, setRubric] = useState((initial?.data.rubric ?? []).join("\n"));
  const [tags, setTags] = useState((initial?.tags ?? []).join(", "));

  return (
    <form
      className="card-editor"
      onSubmit={(e) => {
        e.preventDefault();
        void onSave(toInput({ type, front, back, options, answer, rubric, tags }));
      }}
    >
      <label>
        Type
        <select value={type} onChange={(e) => setType(e.target.value as CardType)}>
          <option value="basic">Basic</option>
          <option value="cloze">Cloze</option>
          <option value="mcq">Multiple choice</option>
          <option value="reversed">Reversed</option>
          <option value="challenge">Challenge (written answer)</option>
        </select>
      </label>
      <label>
        {type === "cloze" ? "Text (wrap hidden parts in {{…}})" : type === "reversed" ? "Term" : "Question"}
        <textarea value={front} onChange={(e) => setFront(e.target.value)} rows={3} required />
      </label>
      {type === "mcq" && (
        <>
          <label>
            Options (one per line)
            <textarea value={options} onChange={(e) => setOptions(e.target.value)} rows={4} />
          </label>
          <label>
            Correct option (1 = first)
            <input
              type="number"
              min={1}
              max={6}
              value={answer + 1}
              onChange={(e) => setAnswer(Math.max(0, Number(e.target.value) - 1))}
            />
          </label>
        </>
      )}
      <label>
        {type === "cloze"
          ? "Extra context (optional)"
          : type === "mcq"
            ? "Explanation"
            : type === "reversed"
              ? "Definition"
              : type === "challenge"
                ? "Reference answer"
                : "Answer"}
        <textarea value={back} onChange={(e) => setBack(e.target.value)} rows={type === "challenge" ? 5 : 3} />
      </label>
      {type === "challenge" && (
        <label>
          Key points the answer must cover (2-6, one per line)
          <textarea value={rubric} onChange={(e) => setRubric(e.target.value)} rows={4} />
        </label>
      )}
      <label>
        Tags (comma separated)
        <input value={tags} onChange={(e) => setTags(e.target.value)} />
      </label>
      <div className="row">
        <button type="submit" className="primary" disabled={busy}>
          Save
        </button>
        <button type="button" onClick={onCancel} disabled={busy}>
          Cancel
        </button>
      </div>
    </form>
  );
}

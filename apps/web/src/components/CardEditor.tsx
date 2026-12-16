import { useState } from "react";
import { useT } from "../i18n";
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

/** Form for creating or editing a card, with interactive MCQ options & radio picker. */
export function CardEditor({ initial, onSave, onCancel, busy }: CardEditorProps) {
  const { t } = useT();
  const [type, setType] = useState<CardType>(initial?.type ?? "basic");
  const [front, setFront] = useState(initial?.front ?? "");
  const [back, setBack] = useState(initial?.back ?? "");
  const [mcqOptions, setMcqOptions] = useState<string[]>(
    initial?.data.options && initial.data.options.length > 0
      ? initial.data.options
      : ["", "", "", ""],
  );
  const [answer, setAnswer] = useState(initial?.data.answer_index ?? 0);
  const [rubric, setRubric] = useState((initial?.data.rubric ?? []).join("\n"));
  const [tags, setTags] = useState((initial?.tags ?? []).join(", "));

  const handleSubmit = (e: React.FormEvent) => {
    e.preventDefault();
    const cleanedOpts: string[] = [];
    let resolvedAnswer = 0;
    mcqOptions.forEach((opt, i) => {
      const trimmed = opt.trim();
      if (trimmed) {
        if (i === answer) resolvedAnswer = cleanedOpts.length;
        cleanedOpts.push(trimmed);
      }
    });
    void onSave(
      toInput({
        type,
        front,
        back,
        options: cleanedOpts.join("\n"),
        answer: resolvedAnswer,
        rubric,
        tags,
      }),
    );
  };

  return (
    <form className="card-editor" onSubmit={handleSubmit}>
      <label>
        {t("editor.type")}
        <select value={type} onChange={(e) => setType(e.target.value as CardType)}>
          <option value="basic">{t("type.basic")}</option>
          <option value="cloze">{t("type.cloze")}</option>
          <option value="mcq">{t("type.mcq")}</option>
          <option value="reversed">{t("type.reversed")}</option>
          <option value="challenge">{t("editor.challengeType")}</option>
        </select>
      </label>

      <label>
        {type === "cloze" ? t("editor.clozeText") : type === "reversed" ? t("editor.term") : t("editor.question")}
        <textarea value={front} onChange={(e) => setFront(e.target.value)} rows={3} required />
      </label>

      {type === "mcq" && (
        <div className="mcq-editor-box">
          <div className="mcq-editor-head">
            <span className="zone-label">{t("editor.options")}</span>
            <button
              type="button"
              className="link-btn"
              onClick={() => setMcqOptions((prev) => [...prev, ""])}
            >
              + Add option
            </button>
          </div>
          <div className="mcq-editor-rows">
            {mcqOptions.map((opt, idx) => (
              <div key={idx} className="mcq-editor-row">
                <input
                  type="radio"
                  name="mcq-correct-option"
                  checked={answer === idx}
                  onChange={() => setAnswer(idx)}
                  aria-label={`Correct option ${idx + 1}`}
                />
                <input
                  type="text"
                  value={opt}
                  placeholder={`Option ${String.fromCharCode(65 + idx)}...`}
                  onChange={(e) => {
                    const next = [...mcqOptions];
                    next[idx] = e.target.value;
                    setMcqOptions(next);
                  }}
                />
                {mcqOptions.length > 2 && (
                  <button
                    type="button"
                    className="btn-secondary btn-sm"
                    aria-label={`Remove option ${idx + 1}`}
                    onClick={() => {
                      const next = mcqOptions.filter((_, i) => i !== idx);
                      setMcqOptions(next);
                      if (answer >= next.length) setAnswer(Math.max(0, next.length - 1));
                    }}
                  >
                    ×
                  </button>
                )}
              </div>
            ))}
          </div>
        </div>
      )}

      <label>
        {type === "cloze"
          ? t("editor.context")
          : type === "mcq"
            ? t("editor.explanation")
            : type === "reversed"
              ? t("editor.definition")
              : type === "challenge"
                ? t("editor.reference")
                : t("editor.answer")}
        <textarea value={back} onChange={(e) => setBack(e.target.value)} rows={type === "challenge" ? 5 : 3} />
      </label>

      {type === "challenge" && (
        <label>
          {t("editor.rubric")}
          <textarea value={rubric} onChange={(e) => setRubric(e.target.value)} rows={4} />
        </label>
      )}

      <label>
        {t("editor.tags")}
        <input value={tags} onChange={(e) => setTags(e.target.value)} />
      </label>

      <div className="row" style={{ justifyContent: "flex-end" }}>
        <button type="button" className="btn-secondary" onClick={onCancel} disabled={busy}>
          {t("common.cancel")}
        </button>
        <button type="submit" className="primary" disabled={busy}>
          {t("common.save")}
        </button>
      </div>
    </form>
  );
}

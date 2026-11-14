import type { CardType, DeckOverrides, GenerationOptions } from "../types";

const CARD_TYPES: { key: CardType; label: string }[] = [
  { key: "basic", label: "Basic Q/A" },
  { key: "cloze", label: "Cloze" },
  { key: "mcq", label: "Multiple choice" },
  { key: "reversed", label: "Reversed" },
  { key: "challenge", label: "Challenge (written, LLM-graded)" },
];

/** Props of OptionsForm. */
export interface OptionsFormProps {
  /** Current values: full options (global) or partial overrides (deck). */
  value: Partial<GenerationOptions> & { new_per_day?: number; reviews_per_day?: number };
  /** Global values shown as the inherited default in deck mode. */
  inherited?: GenerationOptions & { new_per_day: number; reviews_per_day: number };
  /** Called with the new value. */
  onChange: (v: DeckOverrides) => void;
  /** Deck mode: each field may be "inherit" (undefined). */
  deckMode: boolean;
}

/**
 * Edits generation options. In deck mode every field can be left on "inherit",
 * which removes it from the overrides so the global value applies.
 */
export function OptionsForm({ value, inherited, onChange, deckMode }: OptionsFormProps) {
  const set = <K extends keyof DeckOverrides>(k: K, v: DeckOverrides[K] | undefined) => {
    const next: DeckOverrides = { ...(value as DeckOverrides) };
    if (v === undefined) delete next[k];
    else next[k] = v;
    onChange(next);
  };

  /** Renders a select with an optional "inherit" choice. */
  const select = <K extends "difficulty" | "density" | "language" | "answer_length">(
    k: K,
    label: string,
    opts: [NonNullable<DeckOverrides[K]>, string][],
  ) => (
    <label>
      {label}
      <select
        value={(value[k] as string | undefined) ?? ""}
        onChange={(e) => set(k, (e.target.value || undefined) as DeckOverrides[K])}
      >
        {deckMode && <option value="">Inherit ({String(inherited?.[k] ?? "")})</option>}
        {opts.map(([v, l]) => (
          <option key={v} value={v}>
            {l}
          </option>
        ))}
      </select>
    </label>
  );

  /** Renders a tri-state (deck) or two-state (global) boolean. */
  const toggle = (k: "variation" | "include_code" | "auto_tags", label: string) => (
    <label>
      {label}
      <select
        value={value[k] === undefined ? "" : value[k] ? "yes" : "no"}
        onChange={(e) => set(k, e.target.value === "" ? undefined : e.target.value === "yes")}
      >
        {deckMode && <option value="">Inherit ({inherited?.[k] ? "yes" : "no"})</option>}
        <option value="yes">Yes</option>
        <option value="no">No</option>
      </select>
    </label>
  );

  /** Renders a numeric field; empty means inherit in deck mode. */
  const num = (k: "max_cards_per_note" | "new_per_day" | "reviews_per_day", label: string, max: number) => (
    <label>
      {label}
      <input
        type="number"
        min={0}
        max={max}
        placeholder={deckMode ? `Inherit (${inherited?.[k] ?? ""})` : undefined}
        value={value[k] ?? ""}
        onChange={(e) => set(k, e.target.value === "" ? undefined : Number(e.target.value))}
      />
    </label>
  );

  const weights = value.card_types;
  const inheritTypes = deckMode && weights === undefined;

  return (
    <div className="options-form">
      <fieldset>
        <legend>Card types (relative weights)</legend>
        {deckMode && (
          <label className="inline">
            <input
              type="checkbox"
              checked={inheritTypes}
              onChange={(e) => set("card_types", e.target.checked ? undefined : { ...(inherited?.card_types ?? {}) })}
            />
            Inherit global mix
          </label>
        )}
        <div className="grid4">
          {CARD_TYPES.map(({ key, label }) => (
            <label key={key}>
              {label}
              <input
                type="number"
                min={0}
                max={100}
                disabled={inheritTypes}
                value={(inheritTypes ? inherited?.card_types[key] : weights?.[key]) ?? 0}
                onChange={(e) => set("card_types", { ...(weights ?? {}), [key]: Number(e.target.value) })}
              />
            </label>
          ))}
        </div>
      </fieldset>
      <div className="grid2">
        {select("difficulty", "Difficulty", [
          ["recall", "Recall (facts, terms)"],
          ["understanding", "Understanding (why/how)"],
          ["application", "Application (scenarios)"],
        ])}
        {select("density", "Density", [
          ["low", "Low (~2 per 500 words)"],
          ["medium", "Medium (~4 per 500 words)"],
          ["high", "High (~7 per 500 words)"],
        ])}
        {select("language", "Card language", [
          ["source", "Same as note"],
          ["en", "English"],
          ["vi", "Vietnamese"],
        ])}
        {select("answer_length", "Answer length", [
          ["short", "Short"],
          ["detailed", "Detailed"],
        ])}
        {num("max_cards_per_note", "Max cards per note", 100)}
        {toggle("variation", "Question variations")}
        {toggle("include_code", "Cards about code")}
        {toggle("auto_tags", "Auto tags")}
        {deckMode && num("new_per_day", "New cards per day", 9999)}
        {deckMode && num("reviews_per_day", "Reviews per day", 99999)}
      </div>
      <label>
        Custom instructions
        <textarea
          rows={3}
          placeholder={deckMode ? inherited?.custom_instructions || "Inherit (none)" : "e.g. focus on edge cases and gotchas"}
          value={value.custom_instructions ?? ""}
          onChange={(e) => set("custom_instructions", deckMode && e.target.value === "" ? undefined : e.target.value)}
        />
      </label>
    </div>
  );
}

import { useT } from "../i18n";
import type { MessageKey } from "../i18n";
import type { CardType, DeckOverrides, GenerationOptions } from "../types";

const CARD_TYPES: { key: CardType; label: MessageKey }[] = [
  { key: "basic", label: "opt.basicQA" },
  { key: "cloze", label: "type.cloze" },
  { key: "mcq", label: "type.mcq" },
  { key: "reversed", label: "type.reversed" },
  { key: "challenge", label: "opt.challengeGraded" },
];

/** Generation options edited with a select. */
type SelectField = "difficulty" | "density" | "language" | "answer_length";

/** Choices of each select field: value and label key. */
const SELECTS: Record<SelectField, readonly (readonly [string, MessageKey])[]> = {
  difficulty: [
    ["recall", "opt.recall"],
    ["understanding", "opt.understanding"],
    ["application", "opt.application"],
  ],
  density: [
    ["low", "opt.low"],
    ["medium", "opt.medium"],
    ["high", "opt.high"],
  ],
  language: [
    ["source", "opt.sameAsNote"],
    ["en", "opt.english"],
    ["vi", "opt.vietnamese"],
  ],
  answer_length: [
    ["short", "opt.short"],
    ["detailed", "opt.detailed"],
  ],
};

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
  const { t } = useT();
  const set = <K extends keyof DeckOverrides>(k: K, v: DeckOverrides[K] | undefined) => {
    const next: DeckOverrides = { ...(value as DeckOverrides) };
    if (v === undefined) delete next[k];
    else next[k] = v;
    onChange(next);
  };

  /** Translated label of the inherited (global) value of a select field. */
  const inheritedLabel = (k: SelectField): string => {
    const v = inherited?.[k];
    const opt = SELECTS[k].find(([o]) => o === v);
    return opt ? t(opt[1]) : String(v ?? "");
  };

  /** Renders a select with an optional "inherit" choice. */
  const select = <K extends SelectField>(k: K, label: string, opts: readonly (readonly [string, MessageKey])[]) => (
    <label>
      {label}
      <select
        value={(value[k] as string | undefined) ?? ""}
        onChange={(e) => set(k, (e.target.value || undefined) as DeckOverrides[K])}
      >
        {deckMode && <option value="">{t("opt.inherit", { value: inheritedLabel(k) })}</option>}
        {opts.map(([v, l]) => (
          <option key={v} value={v}>
            {t(l)}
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
        {deckMode && <option value="">{t("opt.inherit", { value: inherited?.[k] ? t("common.yes") : t("common.no") })}</option>}
        <option value="yes">{t("common.yes")}</option>
        <option value="no">{t("common.no")}</option>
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
        placeholder={deckMode ? t("opt.inherit", { value: String(inherited?.[k] ?? "") }) : undefined}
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
        <legend>{t("opt.cardTypes")}</legend>
        {deckMode && (
          <label className="inline">
            <input
              type="checkbox"
              checked={inheritTypes}
              onChange={(e) => set("card_types", e.target.checked ? undefined : { ...(inherited?.card_types ?? {}) })}
            />
            {t("opt.inheritMix")}
          </label>
        )}
        <div className="grid4">
          {CARD_TYPES.map(({ key, label }) => (
            <label key={key}>
              {t(label)}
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
        {select("difficulty", t("opt.difficulty"), SELECTS.difficulty)}
        {select("density", t("opt.density"), SELECTS.density)}
        {select("language", t("opt.language"), SELECTS.language)}
        {select("answer_length", t("opt.answerLength"), SELECTS.answer_length)}
        {num("max_cards_per_note", t("opt.maxCards"), 100)}
        {toggle("variation", t("opt.variation"))}
        {toggle("include_code", t("opt.includeCode"))}
        {toggle("auto_tags", t("opt.autoTags"))}
        {deckMode && num("new_per_day", t("opt.newPerDay"), 9999)}
        {deckMode && num("reviews_per_day", t("opt.reviewsPerDay"), 99999)}
      </div>
      <label>
        {t("opt.custom")}
        <textarea
          rows={3}
          placeholder={deckMode ? inherited?.custom_instructions || t("opt.inheritNone") : t("opt.customPlaceholder")}
          value={value.custom_instructions ?? ""}
          onChange={(e) => set("custom_instructions", deckMode && e.target.value === "" ? undefined : e.target.value)}
        />
      </label>
    </div>
  );
}

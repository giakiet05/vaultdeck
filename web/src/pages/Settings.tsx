import { useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { api } from "../api";
import { OptionsForm } from "../components/OptionsForm";
import { ThemeSelect } from "../components/ThemeSelect";
import { ErrorBox, Loading } from "../components/ui";
import { LANGS, useT } from "../i18n";
import type { Lang } from "../i18n";
import { timeAgo } from "../lib/format";
import type { GenerationOptions, Settings } from "../types";

/** Global settings, interface language, plugin tokens and backup export. */
export function SettingsPage() {
  const { t } = useT();
  const settings = useQuery({ queryKey: ["settings"], queryFn: api.settings });
  return (
    <section>
      <h1>{t("settings.title")}</h1>
      <InterfaceSettings />
      {settings.isPending ? (
        <Loading />
      ) : settings.isError ? (
        <ErrorBox error={settings.error} />
      ) : (
        <SettingsForm key={JSON.stringify(settings.data)} initial={settings.data} />
      )}
      <Tokens />
      <DevTools />
      <h2>{t("settings.backup")}</h2>
      <p className="muted">{t("settings.backupHelp")}</p>
      <a className="button" href="/api/export" download>
        {t("settings.download")}
      </a>
    </section>
  );
}

/** Per-device interface preferences: UI language and color theme, side by side. */
function InterfaceSettings() {
  const { t, lang, setLang } = useT();
  return (
    <>
      <h2>{t("settings.interface")}</h2>
      <div className="interface-grid">
        <label>
          {t("settings.uiLanguage")}
          <select value={lang} onChange={(e) => setLang(e.target.value as Lang)}>
            {LANGS.map((l) => (
              <option key={l.lang} value={l.lang} lang={l.lang}>
                {l.label}
              </option>
            ))}
          </select>
        </label>
        <ThemeSelect />
      </div>
      <p className="muted small">{t("settings.uiLanguageHint")}</p>
    </>
  );
}

/** Editable global settings document. */
function SettingsForm({ initial }: { initial: Settings }) {
  const { t } = useT();
  const qc = useQueryClient();
  const [s, setS] = useState<Settings>(initial);
  const [excludes, setExcludes] = useState(initial.excludes.join("\n"));
  const save = useMutation({
    mutationFn: () => api.saveSettings({ ...s, excludes: excludes.split("\n").map((e) => e.trim()).filter(Boolean) }),
    onSuccess: (saved) => qc.setQueryData(["settings"], saved),
  });
  const reset = useMutation({
    mutationFn: api.defaultSettings,
    onSuccess: (d) => {
      setS(d);
      setExcludes(d.excludes.join("\n"));
    },
  });

  /** Updates a top-level numeric/string field. */
  const field = <K extends keyof Settings>(k: K, v: Settings[K]) => setS({ ...s, [k]: v });

  return (
    <form
      onSubmit={(e) => {
        e.preventDefault();
        save.mutate();
      }}
    >
      <h2>{t("settings.generation")}</h2>
      <OptionsForm
        deckMode={false}
        value={s.generation}
        onChange={(g) => setS({ ...s, generation: { ...s.generation, ...g } as GenerationOptions })}
      />
      <label>
        {t("settings.llmModel")}
        <input
          value={s.llm_model}
          placeholder={t("settings.llmModelPlaceholder")}
          onChange={(e) => field("llm_model", e.target.value.trim())}
        />
      </label>

      <h2>{t("settings.review")}</h2>
      <div className="grid2">
        <label>
          {t("opt.newPerDay")}
          <input
            type="number"
            min={0}
            value={s.review.new_per_day}
            onChange={(e) => setS({ ...s, review: { ...s.review, new_per_day: Number(e.target.value) } })}
          />
        </label>
        <label>
          {t("opt.reviewsPerDay")}
          <input
            type="number"
            min={0}
            value={s.review.reviews_per_day}
            onChange={(e) => setS({ ...s, review: { ...s.review, reviews_per_day: Number(e.target.value) } })}
          />
        </label>
        <label>
          {t("settings.retention", { pct: `${Math.round(s.desired_retention * 100)}%` })}
          <input
            type="range"
            min={0.7}
            max={0.99}
            step={0.01}
            value={s.desired_retention}
            onChange={(e) => field("desired_retention", Number(e.target.value))}
          />
        </label>
        <label>
          {t("settings.maxInterval")}
          <input type="number" min={1} value={s.max_interval_days} onChange={(e) => field("max_interval_days", Number(e.target.value))} />
        </label>
        <label>
          {t("settings.timezone")}
          <input value={s.timezone} onChange={(e) => field("timezone", e.target.value)} />
        </label>
        <label>
          {t("settings.rollover")}
          <input type="number" min={0} max={23} value={s.day_rollover_hour} onChange={(e) => field("day_rollover_hour", Number(e.target.value))} />
        </label>
      </div>

      <h2>{t("settings.notes")}</h2>
      <div className="grid2">
        <label>
          {t("settings.excludes")}
          <textarea rows={4} value={excludes} onChange={(e) => setExcludes(e.target.value)} />
        </label>
        <label>
          {t("settings.maxNote")}
          <input type="number" min={1024} value={s.max_note_bytes} onChange={(e) => field("max_note_bytes", Number(e.target.value))} />
        </label>
      </div>

      <div className="row">
        <button type="submit" className="primary" disabled={save.isPending}>
          {t("settings.save")}
        </button>
        <button type="button" onClick={() => reset.mutate()}>
          {t("settings.defaults")}
        </button>
        {save.isSuccess && <span className="ok small">{t("common.saved")}</span>}
      </div>
      <ErrorBox error={save.error ?? reset.error} />
    </form>
  );
}

/**
 * Development mock data: shown only when the server runs with OFS_DEV_TOOLS=true.
 * Delete only reaches decks the server flagged as mock.
 */
function DevTools() {
  const { t } = useT();
  const qc = useQueryClient();
  const status = useQuery({ queryKey: ["devMock"], queryFn: api.mockStatus, retry: false });
  // Mock data touches decks, cards, stats and the review queue, so refresh everything.
  const refreshAll = () => void qc.invalidateQueries();
  const create = useMutation({ mutationFn: api.createMock, onSuccess: refreshAll });
  const remove = useMutation({ mutationFn: api.deleteMock, onSuccess: refreshAll });

  if (status.isPending || status.data === null) return null;
  if (status.isError) return <ErrorBox error={status.error} />;

  const s = status.data;
  const busy = create.isPending || remove.isPending;
  return (
    <div className="dev-tools">
      <h2>{t("dev.title")}</h2>
      <p className="muted">{t("dev.help")}</p>
      <p>{s.decks === 0 ? t("dev.none") : t("dev.summary", { decks: s.decks, cards: s.cards, reviews: s.reviews })}</p>
      <div className="row wrap">
        <button type="button" className="primary" disabled={busy || s.decks > 0} onClick={() => create.mutate()}>
          {create.isPending ? t("dev.creating") : t("dev.create")}
        </button>
        <button
          type="button"
          className="danger-text"
          disabled={busy || s.decks === 0}
          onClick={() =>
            confirm(t("dev.confirmDelete", { decks: s.decks, cards: s.cards, reviews: s.reviews })) &&
            remove.mutate()
          }
        >
          {remove.isPending ? t("dev.deleting") : t("dev.delete")}
        </button>
      </div>
      <ErrorBox error={create.error ?? remove.error} />
    </div>
  );
}

/** Client token management. */
function Tokens() {
  const { t, locale } = useT();
  const qc = useQueryClient();
  const tokens = useQuery({ queryKey: ["tokens"], queryFn: api.tokens });
  const [name, setName] = useState("");
  const [created, setCreated] = useState<string | null>(null);
  const create = useMutation({
    mutationFn: () => api.createToken(name.trim()),
    onSuccess: (t) => {
      setCreated(t.token);
      setName("");
      void qc.invalidateQueries({ queryKey: ["tokens"] });
    },
  });
  const revoke = useMutation({
    mutationFn: api.revokeToken,
    onSuccess: () => void qc.invalidateQueries({ queryKey: ["tokens"] }),
  });

  return (
    <>
      <h2>{t("settings.tokens")}</h2>
      <p className="muted">{t("settings.tokensHelp", { origin: window.location.origin })}</p>
      <form
        className="row"
        onSubmit={(e) => {
          e.preventDefault();
          if (name.trim()) create.mutate();
        }}
      >
        <input placeholder={t("settings.deviceName")} value={name} onChange={(e) => setName(e.target.value)} aria-label={t("settings.tokenName")} />
        <button type="submit" className="primary" disabled={create.isPending || !name.trim()}>
          {t("settings.createToken")}
        </button>
      </form>
      {created && (
        <div className="notice">
          {t("settings.copyToken")}
          <code className="token">{created}</code>
          <button type="button" className="small" onClick={() => void navigator.clipboard?.writeText(created)}>
            {t("settings.copy")}
          </button>
        </div>
      )}
      <ErrorBox error={create.error ?? revoke.error ?? tokens.error} />
      <ul className="plain-list">
        {tokens.data?.map((tok) => (
          <li key={tok.id}>
            <span className={tok.revoked_at ? "muted strike" : ""}>
              {t("settings.tokenLine", {
                name: tok.name,
                created: timeAgo(tok.created_at, new Date(), t, locale),
                used: timeAgo(tok.last_used_at, new Date(), t, locale),
              })}
            </span>
            {!tok.revoked_at && (
              <button
                type="button"
                className="small danger-text"
                onClick={() => confirm(t("settings.confirmRevoke", { name: tok.name })) && revoke.mutate(tok.id)}
              >
                {t("settings.revoke")}
              </button>
            )}
          </li>
        ))}
      </ul>
    </>
  );
}

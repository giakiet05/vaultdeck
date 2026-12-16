import { useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { api, apiBaseUrl, apiUrl } from "../api";
import { ConfirmModal } from "../components/ConfirmModal";
import { OptionsForm } from "../components/OptionsForm";
import { ThemeSelect } from "../components/ThemeSelect";
import { ErrorBox, Loading } from "../components/ui";
import { LANGS, useT } from "../i18n";
import type { Lang } from "../i18n";
import { timeAgo } from "../lib/format";
import type { GenerationOptions, MockSummary, Settings, Token } from "../types";

type SettingsSection = "interface" | "generation" | "review" | "notes" | "tokens" | "backup" | "dev";

/**
 * Global settings with a 2-column Obsidian-style layout: sticky left section navigation
 * and focused content panels on the right. Dev Tools appears only when APP_MODE=dev.
 */
export function SettingsPage() {
  const { t } = useT();
  const settings = useQuery({ queryKey: ["settings"], queryFn: api.settings });
  const mockStatus = useQuery({ queryKey: ["devMock"], queryFn: api.mockStatus, retry: false });
  const [section, setSection] = useState<SettingsSection>("interface");

  const showDev = mockStatus.data !== null && mockStatus.data !== undefined;

  const navItems: { id: SettingsSection; label: string }[] = [
    { id: "interface", label: t("settings.interface") },
    { id: "generation", label: t("settings.generation") },
    { id: "review", label: t("settings.review") },
    { id: "notes", label: t("settings.notes") },
    { id: "tokens", label: t("settings.tokens") },
    { id: "backup", label: t("settings.backup") },
    ...(showDev ? [{ id: "dev" as const, label: t("dev.title") }] : []),
  ];

  return (
    <section className="page-stack">
      <div className="page-header">
        <h1>{t("settings.title")}</h1>
      </div>

      <div className="settings-layout">
        <nav className="panel-card settings-nav" aria-label={t("settings.title")}>
          {navItems.map((item, idx) => (
            <div key={item.id}>
              {idx === 4 && <div className="settings-nav-divider" />}
              <button
                type="button"
                className={`settings-nav-btn${section === item.id ? " is-active" : ""}`}
                aria-current={section === item.id ? "page" : undefined}
                onClick={() => setSection(item.id)}
              >
                {item.label}
              </button>
            </div>
          ))}
        </nav>

        <div className="settings-content">
          {section === "interface" && <InterfaceSettings />}

          {(section === "generation" || section === "review" || section === "notes") && (
            settings.isPending ? (
              <Loading />
            ) : settings.isError ? (
              <ErrorBox error={settings.error} />
            ) : (
              <SettingsForm key={JSON.stringify(settings.data)} initial={settings.data} section={section} />
            )
          )}

          {section === "tokens" && <Tokens />}

          {section === "backup" && (
            <div className="panel-card form-stack">
              <h2>{t("settings.backup")}</h2>
              <p className="muted small">{t("settings.backupHelp")}</p>
              <div>
                <a className="button primary" href={apiUrl("/api/export")} download>
                  {t("settings.download")}
                </a>
              </div>
            </div>
          )}

          {section === "dev" && showDev && <DevTools summary={mockStatus.data!} />}
        </div>
      </div>
    </section>
  );
}

/** Per-device interface preferences: UI language and color theme, side by side. */
function InterfaceSettings() {
  const { t, lang, setLang } = useT();
  return (
    <div className="panel-card form-stack">
      <div className="settings-panel-head">
        <div>
          <h2>{t("settings.interface")}</h2>
          <p className="muted small" style={{ margin: "2px 0 0" }}>
            {t("settings.uiLanguageHint")}
          </p>
        </div>
        <span className="pill badge-active">
          <span className="pill-dot" aria-hidden="true" />
          Auto-saved
        </span>
      </div>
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
    </div>
  );
}

/** Editable global settings document filtered to the active Settings sub-tab. */
function SettingsForm({
  initial,
  section,
}: {
  initial: Settings;
  section: "generation" | "review" | "notes";
}) {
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

  const field = <K extends keyof Settings>(k: K, v: Settings[K]) => setS({ ...s, [k]: v });

  return (
    <form
      className="panel-card form-stack"
      onSubmit={(e) => {
        e.preventDefault();
        save.mutate();
      }}
    >
      {section === "generation" && (
        <>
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
        </>
      )}

      {section === "review" && (
        <>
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
        </>
      )}

      {section === "notes" && (
        <>
          <h2>{t("settings.notes")}</h2>
          <div className="grid2">
            <label>
              {t("settings.excludes")}
              <textarea rows={5} value={excludes} onChange={(e) => setExcludes(e.target.value)} />
            </label>
            <label>
              {t("settings.maxNote")}
              <input type="number" min={1024} value={s.max_note_bytes} onChange={(e) => field("max_note_bytes", Number(e.target.value))} />
            </label>
          </div>
        </>
      )}

      <div className="row">
        <button type="submit" className="primary" disabled={save.isPending}>
          {t("settings.save")}
        </button>
        <button type="button" className="btn-secondary" onClick={() => reset.mutate()}>
          {t("settings.defaults")}
        </button>
        {save.isSuccess && <span className="ok small">{t("common.saved")}</span>}
      </div>
      <ErrorBox error={save.error ?? reset.error} />
    </form>
  );
}

/**
 * Development mock data controls: Generate, Reset and Delete mock data in PostgreSQL.
 * Visible only when the server runs with APP_MODE=dev.
 */
function DevTools({ summary: s }: { summary: MockSummary }) {
  const { t } = useT();
  const qc = useQueryClient();
  const [confirmAction, setConfirmAction] = useState<"reset" | "delete" | null>(null);

  const refreshAll = () => {
    setConfirmAction(null);
    void qc.invalidateQueries();
  };
  const create = useMutation({ mutationFn: api.createMock, onSuccess: refreshAll });
  const reset = useMutation({ mutationFn: api.resetMock, onSuccess: refreshAll });
  const remove = useMutation({ mutationFn: api.deleteMock, onSuccess: refreshAll });

  const busy = create.isPending || reset.isPending || remove.isPending;

  return (
    <div className="panel-card dev-tools form-stack">
      <h2>{t("dev.title")}</h2>
      <p className="muted small">{t("dev.help")}</p>
      <p className="dev-summary">
        {s.decks === 0 ? t("dev.none") : t("dev.summary", { decks: s.decks, cards: s.cards, reviews: s.reviews })}
      </p>
      <div className="row wrap">
        <button type="button" className="primary" disabled={busy || s.decks > 0} onClick={() => create.mutate()}>
          {create.isPending ? t("dev.creating") : t("dev.create")}
        </button>
        <button
          type="button"
          className="btn-secondary"
          disabled={busy || s.decks === 0}
          onClick={() => setConfirmAction("reset")}
        >
          {reset.isPending ? t("dev.resetting") : t("dev.reset")}
        </button>
        <button
          type="button"
          className="btn-danger"
          disabled={busy || s.decks === 0}
          onClick={() => setConfirmAction("delete")}
        >
          {remove.isPending ? t("dev.deleting") : t("dev.delete")}
        </button>
      </div>
      <ErrorBox error={create.error ?? reset.error ?? remove.error} />

      <ConfirmModal
        open={confirmAction !== null}
        title={confirmAction === "reset" ? t("dev.reset") : t("dev.delete")}
        message={
          confirmAction === "reset"
            ? t("dev.confirmReset")
            : t("dev.confirmDelete", { decks: s.decks, cards: s.cards, reviews: s.reviews })
        }
        confirmLabel={confirmAction === "reset" ? t("dev.reset") : t("dev.delete")}
        danger={confirmAction === "delete"}
        busy={busy}
        onCancel={() => setConfirmAction(null)}
        onConfirm={() => {
          if (confirmAction === "reset") reset.mutate();
          else if (confirmAction === "delete") remove.mutate();
        }}
      />
    </div>
  );
}

/** Client token management with confirmation modal on revoke. */
function Tokens() {
  const { t, locale } = useT();
  const qc = useQueryClient();
  const tokens = useQuery({ queryKey: ["tokens"], queryFn: api.tokens });
  const [name, setName] = useState("");
  const [created, setCreated] = useState<string | null>(null);
  const [confirmRevoke, setConfirmRevoke] = useState<Token | null>(null);

  const create = useMutation({
    mutationFn: () => api.createToken(name.trim()),
    onSuccess: (tok) => {
      setCreated(tok.token);
      setName("");
      void qc.invalidateQueries({ queryKey: ["tokens"] });
    },
  });
  const revoke = useMutation({
    mutationFn: api.revokeToken,
    onSuccess: () => {
      setConfirmRevoke(null);
      void qc.invalidateQueries({ queryKey: ["tokens"] });
    },
  });

  const serverOrigin = apiBaseUrl() || window.location.origin;

  return (
    <div className="panel-card form-stack">
      <h2>{t("settings.tokens")}</h2>
      <p className="muted small">{t("settings.tokensHelp", { origin: serverOrigin })}</p>
      <form
        className="row"
        onSubmit={(e) => {
          e.preventDefault();
          if (name.trim()) create.mutate();
        }}
      >
        <input
          placeholder={t("settings.deviceName")}
          value={name}
          onChange={(e) => setName(e.target.value)}
          aria-label={t("settings.tokenName")}
        />
        <button type="submit" className="primary" disabled={create.isPending || !name.trim()}>
          {t("settings.createToken")}
        </button>
      </form>
      {created && (
        <div className="notice">
          <span>{t("settings.copyToken")}</span>
          <code className="token">{created}</code>
          <button type="button" className="btn-secondary btn-sm" onClick={() => void navigator.clipboard?.writeText(created)}>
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
              <button type="button" className="btn-danger btn-sm" onClick={() => setConfirmRevoke(tok)}>
                {t("settings.revoke")}
              </button>
            )}
          </li>
        ))}
      </ul>

      <ConfirmModal
        open={confirmRevoke !== null}
        title={t("settings.revoke")}
        message={confirmRevoke ? t("settings.confirmRevoke", { name: confirmRevoke.name }) : ""}
        confirmLabel={t("settings.revoke")}
        busy={revoke.isPending}
        onCancel={() => setConfirmRevoke(null)}
        onConfirm={() => {
          if (confirmRevoke) revoke.mutate(confirmRevoke.id);
        }}
      />
    </div>
  );
}

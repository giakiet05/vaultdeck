import { useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { api } from "../api";
import { OptionsForm } from "../components/OptionsForm";
import { ErrorBox, Loading } from "../components/ui";
import { timeAgo } from "../lib/format";
import type { GenerationOptions, Settings } from "../types";

/** Global settings, plugin tokens and backup export. */
export function SettingsPage() {
  const settings = useQuery({ queryKey: ["settings"], queryFn: api.settings });
  return (
    <section>
      <h1>Settings</h1>
      {settings.isPending ? (
        <Loading />
      ) : settings.isError ? (
        <ErrorBox error={settings.error} />
      ) : (
        <SettingsForm key={JSON.stringify(settings.data)} initial={settings.data} />
      )}
      <Tokens />
      <h2>Backup</h2>
      <p className="muted">Downloads every deck, note copy, card and review as one JSON file. Tokens are never included.</p>
      <a className="button" href="/api/export" download>
        Download backup
      </a>
    </section>
  );
}

/** Editable global settings document. */
function SettingsForm({ initial }: { initial: Settings }) {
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
      <h2>Card generation defaults</h2>
      <OptionsForm
        deckMode={false}
        value={s.generation}
        onChange={(g) => setS({ ...s, generation: { ...s.generation, ...g } as GenerationOptions })}
      />
      <label>
        LLM model override
        <input
          value={s.llm_model}
          placeholder="Empty = server default (OPENAI_MODEL)"
          onChange={(e) => field("llm_model", e.target.value.trim())}
        />
      </label>

      <h2>Review</h2>
      <div className="grid2">
        <label>
          New cards per day
          <input
            type="number"
            min={0}
            value={s.review.new_per_day}
            onChange={(e) => setS({ ...s, review: { ...s.review, new_per_day: Number(e.target.value) } })}
          />
        </label>
        <label>
          Reviews per day
          <input
            type="number"
            min={0}
            value={s.review.reviews_per_day}
            onChange={(e) => setS({ ...s, review: { ...s.review, reviews_per_day: Number(e.target.value) } })}
          />
        </label>
        <label>
          Desired retention ({Math.round(s.desired_retention * 100)}%)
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
          Maximum interval (days)
          <input type="number" min={1} value={s.max_interval_days} onChange={(e) => field("max_interval_days", Number(e.target.value))} />
        </label>
        <label>
          Timezone
          <input value={s.timezone} onChange={(e) => field("timezone", e.target.value)} />
        </label>
        <label>
          New day starts at (hour)
          <input type="number" min={0} max={23} value={s.day_rollover_hour} onChange={(e) => field("day_rollover_hour", Number(e.target.value))} />
        </label>
      </div>

      <h2>Notes</h2>
      <div className="grid2">
        <label>
          Never track (one pattern per line; "dir/" or a glob)
          <textarea rows={4} value={excludes} onChange={(e) => setExcludes(e.target.value)} />
        </label>
        <label>
          Max note size (bytes)
          <input type="number" min={1024} value={s.max_note_bytes} onChange={(e) => field("max_note_bytes", Number(e.target.value))} />
        </label>
      </div>

      <div className="row">
        <button type="submit" className="primary" disabled={save.isPending}>
          Save settings
        </button>
        <button type="button" onClick={() => reset.mutate()}>
          Load defaults
        </button>
        {save.isSuccess && <span className="ok small">Saved.</span>}
      </div>
      <ErrorBox error={save.error ?? reset.error} />
    </form>
  );
}

/** Client token management. */
function Tokens() {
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
      <h2>Obsidian plugin tokens</h2>
      <p className="muted">
        Create a token, then paste it with this server's URL ({window.location.origin}) into the ofs plugin settings in Obsidian.
      </p>
      <form
        className="row"
        onSubmit={(e) => {
          e.preventDefault();
          if (name.trim()) create.mutate();
        }}
      >
        <input placeholder="Device name, e.g. laptop" value={name} onChange={(e) => setName(e.target.value)} aria-label="Token name" />
        <button type="submit" className="primary" disabled={create.isPending || !name.trim()}>
          Create token
        </button>
      </form>
      {created && (
        <div className="notice">
          Copy this token now — it will not be shown again:
          <code className="token">{created}</code>
          <button type="button" className="small" onClick={() => void navigator.clipboard?.writeText(created)}>
            Copy
          </button>
        </div>
      )}
      <ErrorBox error={create.error ?? revoke.error ?? tokens.error} />
      <ul className="plain-list">
        {tokens.data?.map((t) => (
          <li key={t.id}>
            <span className={t.revoked_at ? "muted strike" : ""}>
              {t.name} · created {timeAgo(t.created_at)} · last used {timeAgo(t.last_used_at)}
            </span>
            {!t.revoked_at && (
              <button
                type="button"
                className="small danger-text"
                onClick={() => confirm(`Revoke "${t.name}"? The plugin using it will stop syncing.`) && revoke.mutate(t.id)}
              >
                Revoke
              </button>
            )}
          </li>
        ))}
      </ul>
    </>
  );
}

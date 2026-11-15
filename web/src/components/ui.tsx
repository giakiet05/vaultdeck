import type { ReactNode } from "react";
import { ApiError, errorText } from "../api";
import { isMessageKey, useT } from "../i18n";

/**
 * Inline error box; renders nothing for a null error. Known server error codes are
 * shown in the interface language, anything else with the server's own message.
 */
export function ErrorBox({ error }: { error: unknown }) {
  const { t } = useT();
  if (error === null || error === undefined) return null;
  const key = error instanceof ApiError ? `err.${error.code}` : "";
  return (
    <p className="error" role="alert">
      {isMessageKey(key) ? t(key) : errorText(error)}
    </p>
  );
}

/** Loading placeholder; what defaults to the translated "Loading". */
export function Loading({ what }: { what?: string }) {
  const { t } = useT();
  return <p className="muted">{what ?? t("common.loading")}…</p>;
}

/** Small labelled number. */
export function Stat({ label, value, hint }: { label: string; value: ReactNode; hint?: string }) {
  return (
    <div className="stat" title={hint}>
      <span className="stat-value">{value}</span>
      <span className="stat-label">{label}</span>
    </div>
  );
}

/** Colored status pill. */
export function Badge({ kind, children }: { kind: string; children: ReactNode }) {
  return <span className={`badge badge-${kind}`}>{children}</span>;
}

import type { ReactNode } from "react";
import { ApiError, errorText } from "../api";
import { isMessageKey, useT } from "../i18n";
import { IconFile, IconFolder, IconVault } from "./Icons";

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

/** Small labelled KPI metric card. */
export function Stat({ label, value, hint }: { label: string; value: ReactNode; hint?: string }) {
  return (
    <div className="stat" title={hint}>
      <span className="stat-label">{label}</span>
      <span className="stat-value">{value}</span>
    </div>
  );
}

/** Status kinds that render with a leading status dot. */
const DOT_KINDS = new Set([
  "active",
  "draft",
  "stale",
  "archived",
  "done",
  "running",
  "queued",
  "failed",
  "new",
  "changed",
  "unchanged",
  "deleted",
  "sync",
  "due",
]);

/** Unified soft-tinted pill badge. */
export function Badge({ kind, children }: { kind: string; children: ReactNode }) {
  const hasDot = DOT_KINDS.has(kind);
  return (
    <span className={`badge pill badge-${kind}`}>
      {hasDot && <span className="pill-dot" aria-hidden="true" />}
      {children}
    </span>
  );
}

/**
 * Unified vault + folder/file path presentation used across Overview, Sources, and Card Inspector.
 *
 * @param vaultName optional vault display name shown in a tinted tag.
 * @param path relative folder or note path inside the vault.
 * @param kind "folder" or "file" for icon selection.
 */
export function SourcePath({
  vaultName,
  path,
  kind = "file",
  fallback,
}: {
  vaultName?: string | null;
  path: string;
  kind?: "file" | "folder";
  fallback?: string;
}) {
  const clean = path.replace(/^\/+|\/+$/g, "");
  const parts = clean ? clean.split("/") : [];

  return (
    <span className="source-path">
      {vaultName && (
        <span className="vault-tag">
          <IconVault width={13} height={13} />
          <span>{vaultName}</span>
        </span>
      )}
      <span className="path-chain" title={vaultName ? `${vaultName}/${path}` : path}>
        {kind === "folder" ? <IconFolder width={14} height={14} className="path-icon" /> : <IconFile width={14} height={14} className="path-icon" />}
        {parts.length === 0 ? (
          <span className="path-leaf">{fallback ?? path}</span>
        ) : (
          parts.map((seg, i) => (
            <span key={i} className="path-seg">
              {i > 0 && <span className="path-sep" aria-hidden="true">/</span>}
              <span className={i === parts.length - 1 ? "path-leaf" : "path-dir"}>{seg}</span>
            </span>
          ))
        )}
      </span>
    </span>
  );
}

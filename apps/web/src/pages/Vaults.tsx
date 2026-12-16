import { useEffect, useState } from "react";
import { Link } from "react-router";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { api } from "../api";
import { VaultTree } from "../components/VaultTree";
import { ErrorBox, Loading } from "../components/ui";
import { useT } from "../i18n";
import { timeAgo } from "../lib/format";
import { buildVaultTree, syncedRoots } from "../lib/vaultTree";
import type { VaultSummary } from "../types";

/**
 * 2-column Synced Vaults Explorer matching the VaultDeck mockup:
 * left column lists connected vaults, right pane displays vault display name, synced roots,
 * linked decks, and the read-only nested folder & note tree.
 */
export function VaultsPage() {
  const { t } = useT();
  const query = useQuery({ queryKey: ["vaults"], queryFn: api.vaults });
  const [selectedId, setSelectedId] = useState("");
  const [search, setSearch] = useState("");
  const [expandedDirs, setExpandedDirs] = useState<Set<string>>(new Set());

  const vaults = query.data ?? [];
  const activeVault = vaults.find((v) => v.id === selectedId) ?? vaults[0] ?? null;

  const vaultNotes = useQuery({
    queryKey: ["vaultNotes", activeVault?.id ?? ""],
    queryFn: () => api.vaultNotes(activeVault!.id),
    enabled: activeVault !== null,
  });

  useEffect(() => {
    if (!activeVault || !vaultNotes.data) return;
    const initial = new Set<string>();
    for (const n of vaultNotes.data) {
      const idx = n.path.indexOf("/");
      if (idx > 0) initial.add(`${activeVault.id}::${n.path.slice(0, idx)}`);
    }
    setExpandedDirs((prev) => {
      const hasForVault = [...prev].some((k) => k.startsWith(`${activeVault.id}::`));
      return hasForVault ? prev : new Set([...prev, ...initial]);
    });
  }, [activeVault, vaultNotes.data]);

  const toggleDir = (key: string) => {
    setExpandedDirs((prev) => {
      const next = new Set(prev);
      if (next.has(key)) next.delete(key);
      else next.add(key);
      return next;
    });
  };

  if (query.isPending) return <Loading />;
  if (query.isError) return <ErrorBox error={query.error} />;

  return (
    <section className="page-stack">
      <div className="page-header">
        <div>
          <h1>{t("vaults.title")}</h1>
          <p className="muted small" style={{ margin: "4px 0 0" }}>
            {t("vaults.hint")}
          </p>
        </div>
      </div>

      {vaults.length === 0 ? (
        <div className="panel-card">
          <p className="muted" style={{ margin: 0 }}>
            {t("vaults.empty")}
          </p>
        </div>
      ) : (
        <div className="vaults-explorer-grid">
          <div className="vaults-sidebar-list">
            {vaults.map((v) => {
              const isSelected = activeVault?.id === v.id;
              return (
                <button
                  key={v.id}
                  type="button"
                  className={`vault-selector-card${isSelected ? " is-selected" : ""}`}
                  onClick={() => setSelectedId(v.id)}
                >
                  <div className="vault-selector-head">
                    <span className="vault-selector-name">{v.name}</span>
                    <code className="muted small">{v.id.slice(0, 6)}</code>
                  </div>
                  <div className="vault-selector-meta">
                    <span className="vault-seen">● {t("vaults.seen", { time: timeAgo(v.last_seen_at, new Date(), t) })}</span>
                    <span>{t("vaults.notes", { n: v.notes })}</span>
                  </div>
                </button>
              );
            })}
          </div>

          {activeVault && (
            <div className="vault-explorer-pane">
              <VaultHeaderCard
                key={activeVault.id + ":" + activeVault.name}
                vault={activeVault}
                roots={syncedRoots(vaultNotes.data ?? [])}
              />

              <div className="panel-card form-stack">
                <div className="panel-head" style={{ marginBottom: 0 }}>
                  <h2>Synced folders &amp; notes</h2>
                  <input
                    type="search"
                    className="vault-tree-search"
                    value={search}
                    onChange={(e) => setSearch(e.target.value)}
                    placeholder="Filter synced folders & notes..."
                    aria-label="Filter synced folders and notes"
                  />
                </div>

                {vaultNotes.isPending ? (
                  <Loading />
                ) : vaultNotes.isError ? (
                  <ErrorBox error={vaultNotes.error} />
                ) : (vaultNotes.data?.length ?? 0) === 0 ? (
                  <p className="muted small" style={{ textAlign: "center", padding: "1.5rem 0", margin: 0 }}>
                    No synced notes in this vault yet.
                  </p>
                ) : (
                  (() => {
                    const tree = buildVaultTree(vaultNotes.data ?? [], search);
                    return tree.totalNotes === 0 ? (
                      <p className="muted small" style={{ textAlign: "center", padding: "1.5rem 0", margin: 0 }}>
                        No synced folders or notes match "{search}".
                      </p>
                    ) : (
                      <VaultTree
                        node={tree}
                        vaultId={activeVault.id}
                        expandedDirs={expandedDirs}
                        onToggleDir={toggleDir}
                        forceExpand={search.trim() !== ""}
                      />
                    );
                  })()
                )}
              </div>
            </div>
          )}
        </div>
      )}
    </section>
  );
}

/** Vault display-name editor, UUID badge, synced roots and linked decks. */
function VaultHeaderCard({ vault, roots }: { vault: VaultSummary; roots: string[] }) {
  const { t } = useT();
  const qc = useQueryClient();
  const [name, setName] = useState(vault.name);
  const save = useMutation({
    mutationFn: () => api.renameVault(vault.id, name),
    onSuccess: async () => {
      await qc.invalidateQueries({ queryKey: ["vaults"] });
      await qc.invalidateQueries({ queryKey: ["sources"] });
      await qc.invalidateQueries({ queryKey: ["notes"] });
      await qc.invalidateQueries({ queryKey: ["cards"] });
    },
  });

  return (
    <div className="panel-card form-stack">
      <div className="vault-header-top">
        <form
          className="vault-form"
          onSubmit={(e) => {
            e.preventDefault();
            save.mutate();
          }}
        >
          <label className="vault-name-field">
            <span>{t("vaults.name")}</span>
            <input value={name} maxLength={200} onChange={(e) => setName(e.target.value)} />
          </label>
          <button type="submit" className="btn-secondary" disabled={save.isPending || name.trim() === "" || name === vault.name}>
            {t("vaults.save")}
          </button>
        </form>
        <code className="vault-id-chip" title={vault.id}>
          ID: {vault.id.slice(0, 13)}
        </code>
      </div>

      <ErrorBox error={save.error} />

      <div className="vault-roots-bar">
        <div className="vault-roots-list">
          <span className="muted small">Synced roots:</span>
          {roots.length === 0 ? (
            <span className="muted small">(none)</span>
          ) : (
            roots.map((r) => (
              <code key={r} className="root-chip">
                {r}
              </code>
            ))
          )}
        </div>
        <span className="muted small">{t("vaults.notes", { n: vault.notes })}</span>
      </div>

      {vault.decks.length > 0 && (
        <div className="vault-decks">
          {vault.decks.map((d) => (
            <Link key={d.id} to={`/decks/${d.id}/sources`} className="badge pill badge-active">
              {d.name}
            </Link>
          ))}
        </div>
      )}
    </div>
  );
}

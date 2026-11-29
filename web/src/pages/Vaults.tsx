import { useState } from "react";
import { Link } from "react-router";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { apiRequest } from "../api";
import { ErrorBox, Loading } from "../components/ui";
import { useT } from "../i18n";
import { timeAgo } from "../lib/format";

/** Account-owned vault summary; machine paths are deliberately absent. */
interface Vault { id: string; name: string; notes: number; last_seen_at: string; decks: { id: string; name: string }[] }

/** Lists logical vaults registered by authenticated plugin uploads. */
export function VaultsPage() {
  const { t } = useT();
  const query = useQuery({ queryKey: ["vaults"], queryFn: () => apiRequest<Vault[]>("/api/vaults") });
  if (query.isPending) return <Loading />;
  if (query.isError) return <ErrorBox error={query.error} />;
  return <section><h1>{t("vaults.title")}</h1><p className="muted">{t("vaults.hint")}</p>{query.data.length === 0 && <p>{t("vaults.empty")}</p>}<div className="vault-list">{query.data.map((v) => <VaultRow key={v.id} vault={v} />)}</div></section>;
}

/** Edits a vault's display name while retaining its logical identity and sources. */
function VaultRow({ vault }: { vault: Vault }) {
  const { t } = useT();
  const qc = useQueryClient();
  const [name, setName] = useState(vault.name);
  const save = useMutation({ mutationFn: () => apiRequest<void>(`/api/vaults/${vault.id}`, { method: "PATCH", body: { name } }), onSuccess: async () => {
    await qc.invalidateQueries({ queryKey: ["vaults"] });
    await qc.invalidateQueries({ queryKey: ["sources"] });
    await qc.invalidateQueries({ queryKey: ["notes"] });
    await qc.invalidateQueries({ queryKey: ["cards"] });
  } });
  return <article className="vault-item"><form onSubmit={(e) => { e.preventDefault(); save.mutate(); }}><label>{t("vaults.name")}<input value={name} maxLength={200} onChange={(e) => setName(e.target.value)} /></label><button type="submit" disabled={save.isPending || name.trim() === "" || name === vault.name}>{t("vaults.save")}</button></form><p className="muted small"><code title={vault.id}>{vault.id.slice(0, 8)}</code> · {t("vaults.notes", { n: vault.notes })} · {t("vaults.seen", { time: timeAgo(vault.last_seen_at, new Date(), t) })}</p><div className="row wrap">{vault.decks.map((d) => <Link key={d.id} to={`/decks/${d.id}/sources`}>{d.name}</Link>)}</div><ErrorBox error={save.error} /></article>;
}

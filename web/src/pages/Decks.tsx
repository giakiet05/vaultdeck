import { useState } from "react";
import { Link, useNavigate } from "react-router";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { api } from "../api";
import { Badge, ErrorBox, Loading } from "../components/ui";
import { useT } from "../i18n";

/** Deck list with a quick "new deck" form. */
export function DecksPage() {
  const { t } = useT();
  const qc = useQueryClient();
  const nav = useNavigate();
  const decks = useQuery({ queryKey: ["decks"], queryFn: api.decks });
  const [name, setName] = useState("");
  const create = useMutation({
    mutationFn: () => api.createDeck({ name, description: "", options: {} }),
    onSuccess: async (d) => {
      await qc.invalidateQueries({ queryKey: ["decks"] });
      void nav(`/decks/${d.id}`);
    },
  });

  return (
    <section>
      <h1>{t("decks.title")}</h1>
      <form
        className="row"
        onSubmit={(e) => {
          e.preventDefault();
          if (name.trim()) create.mutate();
        }}
      >
        <input placeholder={t("decks.newName")} value={name} onChange={(e) => setName(e.target.value)} aria-label={t("decks.newName")} />
        <button type="submit" className="primary" disabled={create.isPending || !name.trim()}>
          {t("common.create")}
        </button>
      </form>
      <ErrorBox error={create.error} />
      <p className="muted small">{t("decks.howToAdd")}</p>

      {decks.isPending ? (
        <Loading />
      ) : decks.isError ? (
        <ErrorBox error={decks.error} />
      ) : (
        <table className="table">
          <thead>
            <tr>
              <th>{t("decks.colDeck")}</th>
              <th>{t("decks.colNotes")}</th>
              <th>{t("decks.colCards")}</th>
              <th>{t("decks.colDue")}</th>
              <th>{t("decks.colNew")}</th>
              <th>{t("decks.colStatus")}</th>
            </tr>
          </thead>
          <tbody>
            {decks.data.map((d) => (
              <tr key={d.id}>
                <td>
                  <Link to={`/decks/${d.id}`}>{d.name}</Link>
                </td>
                <td>{d.counts.notes}</td>
                <td>{d.counts.active + d.counts.stale}</td>
                <td>{d.counts.due_now}</td>
                <td>{d.counts.new}</td>
                <td>
                  {d.counts.drafts > 0 && <Badge kind="draft">{t("badge.drafts", { n: d.counts.drafts })}</Badge>}
                  {d.needs_sync && <Badge kind="sync">{t("badge.needsSync")}</Badge>}
                  {d.is_mock && <Badge kind="mock">{t("badge.mock")}</Badge>}
                </td>
              </tr>
            ))}
          </tbody>
        </table>
      )}
    </section>
  );
}

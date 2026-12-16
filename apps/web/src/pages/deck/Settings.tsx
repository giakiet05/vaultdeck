import { useState } from "react";
import { useNavigate } from "react-router";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { api } from "../../api";
import { ConfirmModal } from "../../components/ConfirmModal";
import { OptionsForm } from "../../components/OptionsForm";
import { ErrorBox } from "../../components/ui";
import { useT } from "../../i18n";
import type { Deck, DeckOverrides } from "../../types";
import { useDeck } from "./DeckLayout";

/** Deck settings tab: name, description, option overrides and separate Danger zone card. */
export function DeckSettings() {
  const { t } = useT();
  const { deck: d } = useDeck();
  const qc = useQueryClient();
  const nav = useNavigate();
  const [confirmDelete, setConfirmDelete] = useState(false);

  const settings = useQuery({ queryKey: ["settings"], queryFn: api.settings });
  const del = useMutation({
    mutationFn: () => api.deleteDeck(d.id),
    onSuccess: async () => {
      setConfirmDelete(false);
      await qc.invalidateQueries({ queryKey: ["decks"] });
      void nav("/decks");
    },
  });

  return (
    <div className="page-stack">
      <div className="panel-card">
        <h2>{t("deckSettings.options")}</h2>
        {settings.data ? (
          <DeckOptions key={d.updated_at} deck={d} inherited={{ ...settings.data.generation, ...settings.data.review }} />
        ) : (
          <ErrorBox error={settings.error} />
        )}
      </div>

      <div className="panel-card danger-card">
        <h2>{t("deckSettings.danger")}</h2>
        <p className="muted small">{t("deckSettings.confirmDelete", { name: d.name })}</p>
        <button type="button" className="btn-danger" disabled={del.isPending} onClick={() => setConfirmDelete(true)}>
          {t("deckSettings.delete")}
        </button>
        <ErrorBox error={del.error} />
      </div>

      <ConfirmModal
        open={confirmDelete}
        title={t("deckSettings.delete")}
        message={t("deckSettings.confirmDelete", { name: d.name })}
        confirmLabel={t("deckSettings.delete")}
        busy={del.isPending}
        onCancel={() => setConfirmDelete(false)}
        onConfirm={() => del.mutate()}
      />
    </div>
  );
}

/** Name, description and option overrides of a deck. */
function DeckOptions({ deck, inherited }: { deck: Deck; inherited: Parameters<typeof OptionsForm>[0]["inherited"] }) {
  const { t } = useT();
  const qc = useQueryClient();
  const [name, setName] = useState(deck.name);
  const [description, setDescription] = useState(deck.description);
  const [options, setOptions] = useState<DeckOverrides>(deck.options);
  const save = useMutation({
    mutationFn: () => api.updateDeck(deck.id, { name, description, options }),
    onSuccess: (d) => {
      qc.setQueryData(["deck", deck.id], d);
      void qc.invalidateQueries({ queryKey: ["decks"] });
    },
  });

  return (
    <form
      className="form-stack"
      onSubmit={(e) => {
        e.preventDefault();
        save.mutate();
      }}
    >
      <div className="grid2">
        <label>
          {t("deckSettings.name")}
          <input value={name} onChange={(e) => setName(e.target.value)} required />
        </label>
        <label>
          {t("deckSettings.description")}
          <input value={description} onChange={(e) => setDescription(e.target.value)} />
        </label>
      </div>
      <OptionsForm deckMode value={options} inherited={inherited} onChange={setOptions} />
      <p className="muted small">{t("deckSettings.applyNote")}</p>
      <div className="row">
        <button type="submit" className="primary" disabled={save.isPending}>
          {t("deckSettings.save")}
        </button>
        {save.isSuccess && <span className="ok small">{t("common.saved")}</span>}
      </div>
      <ErrorBox error={save.error} />
    </form>
  );
}

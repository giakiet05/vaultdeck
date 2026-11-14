import { useState } from "react";
import { useNavigate } from "react-router";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { api } from "../../api";
import { OptionsForm } from "../../components/OptionsForm";
import { ErrorBox } from "../../components/ui";
import type { Deck, DeckOverrides } from "../../types";
import { useDeck } from "./DeckLayout";

/** Deck settings tab: name, description, option overrides and deletion. */
export function DeckSettings() {
  const { deck: d } = useDeck();
  const qc = useQueryClient();
  const nav = useNavigate();
  const settings = useQuery({ queryKey: ["settings"], queryFn: api.settings });
  const del = useMutation({
    mutationFn: () => api.deleteDeck(d.id),
    onSuccess: async () => {
      await qc.invalidateQueries({ queryKey: ["decks"] });
      void nav("/decks");
    },
  });

  return (
    <>
      <h2>Options</h2>
      {settings.data ? (
        <DeckOptions key={d.updated_at} deck={d} inherited={{ ...settings.data.generation, ...settings.data.review }} />
      ) : (
        <ErrorBox error={settings.error} />
      )}

      <h2>Danger zone</h2>
      <button
        type="button"
        className="danger"
        disabled={del.isPending}
        onClick={() => {
          if (confirm(`Delete deck "${d.name}" with all its cards and review history? This cannot be undone.`)) del.mutate();
        }}
      >
        Delete deck
      </button>
      <ErrorBox error={del.error} />
    </>
  );
}

/** Name, description and option overrides of a deck. */
function DeckOptions({ deck, inherited }: { deck: Deck; inherited: Parameters<typeof OptionsForm>[0]["inherited"] }) {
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
      onSubmit={(e) => {
        e.preventDefault();
        save.mutate();
      }}
    >
      <div className="grid2">
        <label>
          Name
          <input value={name} onChange={(e) => setName(e.target.value)} required />
        </label>
        <label>
          Description
          <input value={description} onChange={(e) => setDescription(e.target.value)} />
        </label>
      </div>
      <OptionsForm deckMode value={options} inherited={inherited} onChange={setOptions} />
      <p className="muted small">Option changes apply to the next sync. Existing cards are not regenerated automatically.</p>
      <button type="submit" className="primary" disabled={save.isPending}>
        Save deck
      </button>
      {save.isSuccess && <span className="ok small"> Saved.</span>}
      <ErrorBox error={save.error} />
    </form>
  );
}

import { useCallback, useEffect, useState } from "react";
import { Link, useSearchParams } from "react-router";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { api } from "../api";
import { CardFace } from "../components/CardFace";
import { ErrorBox, Loading } from "../components/ui";
import { formatInterval } from "../lib/format";
import type { Rating } from "../types";

const RATINGS: { r: Rating; label: string; cls: string }[] = [
  { r: 1, label: "Again", cls: "again" },
  { r: 2, label: "Hard", cls: "hard" },
  { r: 3, label: "Good", cls: "good" },
  { r: 4, label: "Easy", cls: "easy" },
];

/**
 * Review session: shows one card at a time, reveals the answer, records the rating.
 * Keyboard: Space/Enter reveal, 1-4 rate, A-F pick a multiple-choice option.
 */
export function ReviewPage() {
  const [params] = useSearchParams();
  const deckId = params.get("deck") ?? undefined;
  const qc = useQueryClient();
  const [revealed, setRevealed] = useState(false);
  const [done, setDone] = useState(0);

  const next = useQuery({ queryKey: ["next", deckId], queryFn: () => api.nextCard(deckId), refetchOnWindowFocus: false });
  const rate = useMutation({
    mutationFn: ({ id, r }: { id: string; r: Rating }) => api.rate(id, r),
    onSuccess: async () => {
      setRevealed(false);
      setDone((d) => d + 1);
      await qc.invalidateQueries({ queryKey: ["next", deckId] });
      void qc.invalidateQueries({ queryKey: ["stats"] });
    },
  });

  const card = next.data?.card ?? null;

  const onRate = useCallback(
    (r: Rating) => {
      if (card && revealed && !rate.isPending) rate.mutate({ id: card.id, r });
    },
    [card, revealed, rate],
  );

  useEffect(() => {
    /** Global keyboard shortcuts for the session. */
    const onKey = (e: KeyboardEvent) => {
      if (!card || e.target instanceof HTMLInputElement || e.target instanceof HTMLTextAreaElement) return;
      if (!revealed && (e.key === " " || e.key === "Enter") && card.type !== "mcq") {
        e.preventDefault();
        setRevealed(true);
      } else if (revealed && ["1", "2", "3", "4"].includes(e.key)) {
        onRate(Number(e.key) as Rating);
      }
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [card, revealed, onRate]);

  if (next.isPending) return <Loading what="Loading review" />;
  if (next.isError) return <ErrorBox error={next.error} />;

  const rem = next.data.remaining;
  if (!card) {
    return (
      <section className="review-done">
        <h1>All done{done > 0 ? ` — ${done} card${done === 1 ? "" : "s"} reviewed` : ""}</h1>
        {next.data.next_due_at ? (
          <p>A learning card is due in {formatInterval(next.data.next_due_at)}. Come back then, or keep this tab open.</p>
        ) : (
          <p>Nothing is due right now. New cards unlock tomorrow according to your daily limit.</p>
        )}
        <div className="row">
          <button type="button" onClick={() => void next.refetch()}>
            Check again
          </button>
          <Link to="/">Back to dashboard</Link>
        </div>
      </section>
    );
  }

  return (
    <section className="review">
      <div className="review-counts" aria-label="remaining today">
        <span className="count-new" title="new">{rem.new}</span>
        <span className="count-learning" title="learning">{rem.learning}</span>
        <span className="count-review" title="review">{rem.review}</span>
      </div>

      <CardFace
        key={card.id}
        card={card}
        front={next.data.front}
        revealed={revealed}
        onPick={() => setRevealed(true)}
      />

      <ErrorBox error={rate.error} />

      {!revealed ? (
        card.type !== "mcq" && (
          <button type="button" className="primary reveal" onClick={() => setRevealed(true)}>
            Show answer <kbd>Space</kbd>
          </button>
        )
      ) : (
        <div className="ratings">
          {RATINGS.map(({ r, label, cls }) => (
            <button key={r} type="button" className={`rate ${cls}`} disabled={rate.isPending} onClick={() => onRate(r)}>
              <span className="rate-ivl">{next.data.intervals[r] ? formatInterval(next.data.intervals[r]!) : ""}</span>
              {label} <kbd>{r}</kbd>
            </button>
          ))}
        </div>
      )}
      {card.status === "stale" && <p className="muted small">This card's note changed; a newer version is waiting in drafts.</p>}
    </section>
  );
}

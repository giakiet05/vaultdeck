import { useQuery } from "@tanstack/react-query";
import { Navigate, NavLink, Route, Routes, useSearchParams } from "react-router";
import { getHealth } from "./api";
import { DashboardPage } from "./pages/Dashboard";
import { DeckCards } from "./pages/deck/Cards";
import { DeckDrafts } from "./pages/deck/Drafts";
import { DeckLayout } from "./pages/deck/DeckLayout";
import { DeckOverview } from "./pages/deck/Overview";
import { DeckSettings } from "./pages/deck/Settings";
import { DeckSources } from "./pages/deck/Sources";
import { DecksPage } from "./pages/Decks";
import { ReviewPage } from "./pages/Review";
import { SettingsPage } from "./pages/Settings";
import { ThemeToggle } from "./components/ThemeToggle";

/** App shell: navigation, server health indicator and routes. */
export function App() {
  const health = useQuery({ queryKey: ["health"], queryFn: () => getHealth(), refetchInterval: 30_000 });

  let status: string;
  let ok = false;
  if (health.isPending) {
    status = "checking…";
  } else if (health.isError) {
    status = `server unreachable (${health.error.message})`;
  } else if (health.data.status === "ok") {
    status = "server ok · database ok";
    ok = true;
  } else {
    status = `server degraded · database ${health.data.database}`;
  }

  return (
    <div className="app">
      <header className="topbar">
        <NavLink to="/" className="brand" end>
          ofs
        </NavLink>
        <nav>
          <NavLink to="/review">Review</NavLink>
          <NavLink to="/decks">Decks</NavLink>
          <NavLink to="/settings">Settings</NavLink>
        </nav>
        <span role="status" className={`health ${ok ? "ok" : "warn"}`} title={status}>
          <span className="dot" aria-hidden /> <span className="health-text">{status}</span>
        </span>
        <ThemeToggle />
      </header>
      <main>
        <Routes>
          <Route path="/" element={<DashboardPage />} />
          <Route path="/review" element={<ReviewPage />} />
          <Route path="/decks" element={<DecksPage />} />
          <Route path="/decks/:id" element={<DeckLayout />}>
            <Route index element={<DeckOverview />} />
            <Route path="cards" element={<DeckCards />} />
            <Route path="drafts" element={<DeckDrafts />} />
            <Route path="sources" element={<DeckSources />} />
            <Route path="settings" element={<DeckSettings />} />
          </Route>
          <Route path="/cards" element={<LegacyCardsRedirect />} />
          <Route path="/settings" element={<SettingsPage />} />
          <Route path="*" element={<p>Page not found.</p>} />
        </Routes>
      </main>
    </div>
  );
}

/**
 * Keeps old /cards?deck=X links working now that cards live inside a deck.
 * Redirects to that deck's cards tab (keeping the other filters), or to the deck list without a deck.
 */
function LegacyCardsRedirect() {
  const [params] = useSearchParams();
  const deck = params.get("deck");
  if (!deck) return <Navigate to="/decks" replace />;
  const rest = new URLSearchParams(params);
  rest.delete("deck");
  const qs = rest.toString();
  return <Navigate to={`/decks/${encodeURIComponent(deck)}/cards${qs ? `?${qs}` : ""}`} replace />;
}

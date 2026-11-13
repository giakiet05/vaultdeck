import { useQuery } from "@tanstack/react-query";
import { NavLink, Route, Routes } from "react-router";
import { getHealth } from "./api";
import { CardsPage } from "./pages/Cards";
import { DashboardPage } from "./pages/Dashboard";
import { DeckDetailPage } from "./pages/DeckDetail";
import { DecksPage } from "./pages/Decks";
import { DraftsPage } from "./pages/Drafts";
import { ReviewPage } from "./pages/Review";
import { SettingsPage } from "./pages/Settings";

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
          <NavLink to="/cards">Cards</NavLink>
          <NavLink to="/settings">Settings</NavLink>
        </nav>
        <span role="status" className={`health ${ok ? "ok" : "warn"}`} title={status}>
          <span className="dot" aria-hidden /> <span className="health-text">{status}</span>
        </span>
      </header>
      <main>
        <Routes>
          <Route path="/" element={<DashboardPage />} />
          <Route path="/review" element={<ReviewPage />} />
          <Route path="/decks" element={<DecksPage />} />
          <Route path="/decks/:id" element={<DeckDetailPage />} />
          <Route path="/decks/:id/drafts" element={<DraftsPage />} />
          <Route path="/cards" element={<CardsPage />} />
          <Route path="/settings" element={<SettingsPage />} />
          <Route path="*" element={<p>Page not found.</p>} />
        </Routes>
      </main>
    </div>
  );
}

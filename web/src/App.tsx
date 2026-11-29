import { AccountMenu } from "./components/AccountMenu";
import { AuthGate } from "./components/AuthGate";
import { VaultsPage } from "./pages/Vaults";
import { Navigate, NavLink, Route, Routes, useSearchParams } from "react-router";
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
import { I18nProvider, useT } from "./i18n";

/** Root component: provides the interface language to the shell. */
export function App() {
  return (
    <I18nProvider>
      <AuthGate><Shell /></AuthGate>
    </I18nProvider>
  );
}

/** App shell: navigation, account menu and routes. */
function Shell() {
  const { t } = useT();

  return (
    <div className="app">
      <header className="topbar">
        <NavLink to="/" className="brand" end>
          ofs
        </NavLink>
        <nav>
          <NavLink to="/review">{t("nav.review")}</NavLink>
          <NavLink to="/decks">{t("nav.decks")}</NavLink>
          <NavLink to="/vaults">{t("vaults.title")}</NavLink>
          <NavLink to="/settings">{t("nav.settings")}</NavLink>
        </nav>
        <AccountMenu />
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
          <Route path="/vaults" element={<VaultsPage />} />
          <Route path="/settings" element={<SettingsPage />} />
          <Route path="*" element={<p>{t("app.notFound")}</p>} />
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

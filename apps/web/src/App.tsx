import { useState } from "react";
import { Navigate, NavLink, Route, Routes, useSearchParams } from "react-router";
import { useQuery } from "@tanstack/react-query";
import { api, appVersion, getHealth } from "./api";
import { AccountMenu } from "./components/AccountMenu";
import { AuthGate } from "./components/AuthGate";
import { IconAlert, IconClose, IconDashboard, IconDecks, IconMenu, IconReview, IconTag, IconVault } from "./components/Icons";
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
import { VaultsPage } from "./pages/Vaults";
import { I18nProvider, useT } from "./i18n";

/** Root component: provides the interface language and auth gate to the shell. */
export function App() {
  return (
    <I18nProvider>
      <AuthGate>
        <Shell />
      </AuthGate>
    </I18nProvider>
  );
}

/** App shell matching the VaultDeck mockup: Obsidian left sidebar on desktop + mobile topbar/drawer. */
function Shell() {
  const { t } = useT();
  const [drawerOpen, setDrawerOpen] = useState(false);

  const decks = useQuery({ queryKey: ["decks"], queryFn: api.decks });
  const vaults = useQuery({ queryKey: ["vaults"], queryFn: api.vaults });
  const health = useQuery({ queryKey: ["health"], queryFn: () => getHealth(), staleTime: 60_000 });
  const totalDue = (decks.data ?? []).reduce((sum, d) => sum + (d.counts?.due_now ?? 0), 0);
  const webVersion = appVersion();
  const serverVersion = health.data?.version?.trim() || undefined;
  const versionMismatch = Boolean(serverVersion && serverVersion !== webVersion);

  const closeDrawer = () => setDrawerOpen(false);

  return (
    <div className="app-shell">
      <header className="mobile-topbar">
        <div className="row">
          <button
            type="button"
            className="icon-btn"
            aria-label={t("nav.menu")}
            aria-expanded={drawerOpen}
            onClick={() => setDrawerOpen((v) => !v)}
          >
            <IconMenu width={18} height={18} />
          </button>
          <NavLink to="/" className="brand-link" end onClick={closeDrawer}>
            <span className="brand-mark sm">VD</span>
            <span className="brand-name">VaultDeck</span>
          </NavLink>
        </div>
        {totalDue > 0 && (
          <NavLink to="/review" className="nav-count accent" style={{ textDecoration: "none", padding: "0.2rem 0.6rem" }}>
            {t("badge.due", { n: totalDue })}
          </NavLink>
        )}
      </header>

      {drawerOpen && <div className="sidebar-backdrop" onClick={closeDrawer} aria-hidden="true" />}

      <aside className={`sidebar${drawerOpen ? " is-open" : ""}`}>
        <div className="sidebar-head">
          <NavLink to="/" className="brand-link" end onClick={closeDrawer}>
            <span className="brand-mark sm">VD</span>
            <span className="brand-name">VaultDeck</span>
          </NavLink>
          <button
            type="button"
            className="icon-btn mobile-only"
            aria-label={t("common.close")}
            onClick={closeDrawer}
          >
            <IconClose width={18} height={18} />
          </button>
        </div>

        <nav className="sidebar-nav" aria-label="Primary">
          <NavLink to="/" end onClick={closeDrawer}>
            <IconDashboard />
            <span>{t("nav.dashboard")}</span>
          </NavLink>
          <NavLink to="/review" onClick={closeDrawer}>
            <IconReview />
            <span>{t("nav.review")}</span>
            {totalDue > 0 && <span className="nav-count accent">{totalDue}</span>}
          </NavLink>
          <NavLink to="/decks" onClick={closeDrawer}>
            <IconDecks />
            <span>{t("nav.decks")}</span>
            {decks.data && decks.data.length > 0 && <span className="nav-count">{decks.data.length}</span>}
          </NavLink>
          <NavLink to="/vaults" onClick={closeDrawer}>
            <IconVault />
            <span>{t("vaults.title")}</span>
            {vaults.data && vaults.data.length > 0 && <span className="nav-count">{vaults.data.length}</span>}
          </NavLink>
        </nav>

        {decks.data && decks.data.length > 0 && (
          <div className="sidebar-section">
            <div className="sidebar-section-head">
              <span className="sidebar-section-label">{t("nav.quickDecks")}</span>
              <NavLink to="/decks" className="sidebar-all-link" onClick={closeDrawer}>
                All
              </NavLink>
            </div>
            <div className="quick-decks">
              {decks.data.slice(0, 6).map((d) => (
                <NavLink key={d.id} to={`/decks/${d.id}`} className="quick-deck-link" onClick={closeDrawer}>
                  <span className="quick-deck-name">{d.name}</span>
                  {d.counts.due_now > 0 ? (
                    <span className="quick-deck-due">{d.counts.due_now}</span>
                  ) : d.needs_sync ? (
                    <span className="pill badge-sync" style={{ padding: "0.05rem 0.4rem", fontSize: "0.68rem" }}>
                      sync
                    </span>
                  ) : (
                    <span className="quick-deck-ok">0</span>
                  )}
                </NavLink>
              ))}
            </div>
          </div>
        )}

        <div className="sidebar-foot">
          <AccountMenu onNavigate={closeDrawer} />
          <div
            className={`sidebar-version${versionMismatch ? " version-mismatch" : ""}`}
            title={`Web ${webVersion}${serverVersion ? ` · server ${serverVersion}` : ""}`}
          >
            {versionMismatch ? <IconAlert width={13} height={13} /> : <IconTag width={13} height={13} />}
            <span>
              {t("app.version")} {webVersion}
              {versionMismatch && <small> · server {serverVersion}</small>}
            </span>
          </div>
        </div>
      </aside>

      <main className="app-main">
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

/** Keeps old /cards?deck=X links working now that cards live inside a deck. */
function LegacyCardsRedirect() {
  const [params] = useSearchParams();
  const deck = params.get("deck");
  if (!deck) return <Navigate to="/decks" replace />;
  const rest = new URLSearchParams(params);
  rest.delete("deck");
  const qs = rest.toString();
  return <Navigate to={`/decks/${encodeURIComponent(deck)}/cards${qs ? `?${qs}` : ""}`} replace />;
}

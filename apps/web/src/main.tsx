import { StrictMode } from "react";
import { createRoot } from "react-dom/client";
import { BrowserRouter } from "react-router";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { App } from "./App";
import { applyLang, loadLang } from "./i18n";
import { applyTheme, loadTheme } from "./lib/theme";
import "./styles.css";

// Apply the saved theme before the first render so the page never flashes the other theme.
applyTheme(loadTheme());
applyLang(loadLang());

const root = document.getElementById("root");
if (!root) {
  throw new Error("missing #root element in index.html");
}

const queryClient = new QueryClient({ defaultOptions: { queries: { staleTime: 5_000, retry: 1 } } });

createRoot(root).render(
  <StrictMode>
    <QueryClientProvider client={queryClient}>
      <BrowserRouter>
        <App />
      </BrowserRouter>
    </QueryClientProvider>
  </StrictMode>,
);

// Register the service worker so the app can be installed on phones (PWA).
if ("serviceWorker" in navigator && import.meta.env.PROD) {
  window.addEventListener("load", () => {
    navigator.serviceWorker.register("/sw.js").catch((err: unknown) => {
      console.warn("vaultdeck: service worker registration failed", { error: String(err) });
    });
  });
}

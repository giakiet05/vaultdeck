import { createContext, useContext, useEffect, useState, type ReactNode } from "react";
import { useQueryClient } from "@tanstack/react-query";
import { ApiError, apiRequest, errorText, setCSRFToken } from "../api";
import { useT } from "../i18n";

/** A Google-linked account with the anti-CSRF token for its current browser session. */
interface Session { user: { id: string; name: string; email: string; picture?: string }; csrf_token: string }

/** Authenticated profile and logout operation shared with the navigation avatar. */
interface AccountContextValue { user: Session["user"]; loggingOut: boolean; logout: () => Promise<void> }
const AccountContext = createContext<AccountContextValue | null>(null);

/** Returns the authenticated account; callers must be inside AuthGate. */
export function useAccount(): AccountContextValue {
  const value = useContext(AccountContext);
  if (!value) throw new Error("Account context is unavailable outside AuthGate");
  return value;
}

/** Loads browser authentication before mounting any private application queries. */
export function AuthGate({ children }: { children: ReactNode }) {
  const { t } = useT();
  const qc = useQueryClient();
  const [session, setSession] = useState<Session | null>();
  const [error, setError] = useState("");
  const [configured, setConfigured] = useState<boolean>();
  const [loggingOut, setLoggingOut] = useState(false);

  useEffect(() => {
    let alive = true;
    apiRequest<Session>("/api/auth/me").then((s) => {
      if (alive) { setCSRFToken(s.csrf_token); setSession(s); }
    }).catch((err: unknown) => {
      if (!alive) return;
      if (err instanceof ApiError && err.status === 401) setSession(null);
      else setError(errorText(err));
    });
    /** Clears account data when an API reports that the session has expired. */
    const expired = () => {
      setCSRFToken(""); setSession(null);
      void qc.cancelQueries().then(() => qc.clear());
    };
    window.addEventListener("ofs:unauthorized", expired);
    return () => { alive = false; window.removeEventListener("ofs:unauthorized", expired); };
  }, [qc]);

  useEffect(() => {
    if (session !== null) return;
    let alive = true;
    apiRequest<{ configured: boolean }>("/api/auth/status").then((s) => { if (alive) setConfigured(s.configured); })
      .catch((err: unknown) => { if (alive) setError(errorText(err)); });
    return () => { alive = false; };
  }, [session]);

  /** Revokes the session before discarding cached private data on this browser. */
  const logout = async () => {
    setLoggingOut(true); setError("");
    try {
      await apiRequest<void>("/api/auth/logout", { method: "POST" });
      setCSRFToken(""); setSession(null);
      await qc.cancelQueries(); qc.clear();
    } catch (err) { setError(errorText(err)); }
    finally { setLoggingOut(false); }
  };

  if (session === undefined) return <main className="login-panel"><p role={error ? "alert" : "status"}>{error || t("auth.loading")}</p><button type="button" onClick={() => window.location.reload()}>{t("auth.retry")}</button></main>;
  if (session === null) return (
    <main className="login-panel">
      <h1>ofs</h1><p>{t("auth.description")}</p>
      {error && <p role="alert">{error}</p>}
      {configured === false ? <p role="status">{t("auth.setup")}</p> : configured === true ? <a className="button primary" href="/api/auth/google/start">{t("auth.google")}</a> : <p role="status">{t("auth.loading")}</p>}
    </main>
  );
  return <AccountContext.Provider value={{ user: session.user, loggingOut, logout }}>
    {error && <p role="alert">{error}</p>}{children}
  </AccountContext.Provider>;
}

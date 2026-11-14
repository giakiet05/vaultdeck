import { useState } from "react";
import { applyTheme, loadTheme, nextTheme, saveTheme, THEME_LABEL } from "../lib/theme";
import type { ThemePref } from "../lib/theme";

/** Stroke icon of a preference: monitor (system), sun (light) or moon (dark). */
function ThemeIcon({ pref }: { pref: ThemePref }) {
  return (
    <svg viewBox="0 0 24 24" width="18" height="18" aria-hidden fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round">
      {pref === "system" && (
        <>
          <rect x="3" y="4" width="18" height="12" rx="2" />
          <path d="M8 20h8M12 16v4" />
        </>
      )}
      {pref === "light" && (
        <>
          <circle cx="12" cy="12" r="4" />
          <path d="M12 2v2M12 20v2M4.9 4.9l1.4 1.4M17.7 17.7l1.4 1.4M2 12h2M20 12h2M4.9 19.1l1.4-1.4M17.7 6.3l1.4-1.4" />
        </>
      )}
      {pref === "dark" && <path d="M20 14.5A8 8 0 0 1 9.5 4a8 8 0 1 0 10.5 10.5z" />}
    </svg>
  );
}

/** Top-bar button cycling the color theme: System, Light, Dark. Saved per device. */
export function ThemeToggle() {
  const [pref, setPref] = useState<ThemePref>(loadTheme);
  const next = nextTheme(pref);
  const label = `Theme: ${THEME_LABEL[pref]}. Switch to ${THEME_LABEL[next]}`;

  /** Moves to the next preference and applies it right away. */
  const cycle = () => {
    applyTheme(next);
    saveTheme(next);
    setPref(next);
  };

  return (
    <button type="button" className="theme-toggle" onClick={cycle} aria-label={label} title={label}>
      <ThemeIcon pref={pref} />
      <span className="theme-label">{THEME_LABEL[pref]}</span>
    </button>
  );
}

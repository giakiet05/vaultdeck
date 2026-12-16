/** Color theme preference: follow the OS, or force light/dark. */
export type ThemePref = "system" | "light" | "dark";

/** localStorage key of the per-device theme preference. */
export const THEME_KEY = "vaultdeck.theme";

/** Preferences in the order the Settings dropdown lists them. */
export const THEMES: readonly ThemePref[] = ["system", "light", "dark"];

/**
 * Narrows an arbitrary stored value to a preference.
 *
 * @param v stored value.
 * @returns the preference, "system" when v is missing or unknown.
 */
export function parseTheme(v: unknown): ThemePref {
  return v === "light" || v === "dark" ? v : "system";
}

/**
 * Reads the saved preference. Storage can be blocked (private mode, disabled site data),
 * in which case the app simply follows the OS.
 */
export function loadTheme(): ThemePref {
  try {
    return parseTheme(localStorage.getItem(THEME_KEY));
  } catch (err) {
    console.warn("vaultdeck: theme preference unavailable", { error: String(err) });
    return "system";
  }
}

/**
 * Saves the preference; failures only cost persistence across reloads.
 *
 * @param pref preference to save.
 */
export function saveTheme(pref: ThemePref): void {
  try {
    if (pref === "system") localStorage.removeItem(THEME_KEY);
    else localStorage.setItem(THEME_KEY, pref);
  } catch (err) {
    console.warn("vaultdeck: could not save theme preference", { error: String(err) });
  }
}

/**
 * Applies a preference to the document. "system" removes the override so the
 * prefers-color-scheme media query decides.
 *
 * @param pref preference to apply.
 */
export function applyTheme(pref: ThemePref): void {
  const root = document.documentElement;
  if (pref === "system") {
    delete root.dataset.theme;
  } else {
    root.dataset.theme = pref;
  }
}

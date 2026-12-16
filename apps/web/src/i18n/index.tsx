import { createContext, useCallback, useContext, useMemo, useState } from "react";
import type { ReactNode } from "react";
import { en } from "./en";
import type { MessageKey, Messages } from "./en";
import { vi } from "./vi";

export type { MessageKey } from "./en";

/** Supported interface languages. */
export type Lang = "en" | "vi";

/** Languages offered in Settings, each labelled in its own language. */
export const LANGS: { lang: Lang; label: string }[] = [
  { lang: "en", label: "English" },
  { lang: "vi", label: "Tiếng Việt" },
];

/** localStorage key of the per-device interface language. */
export const LANG_KEY = "vaultdeck.lang";

/** BCP 47 locale used for dates and numbers. */
export const LOCALES: Record<Lang, string> = { en: "en-US", vi: "vi-VN" };

const DICTS: Record<Lang, Messages> = { en, vi };

/** Values substituted into {placeholders}; n also selects the plural form. */
export type Vars = Record<string, string | number>;

/** Translation function bound to a language. */
export type TFn = (key: MessageKey, vars?: Vars) => string;

/**
 * Translates a key. "one|other" messages pick a form from vars.n; {name}
 * placeholders without a value are left as is (so literal "{{…}}" survives).
 *
 * @param lang interface language.
 * @param key message key.
 * @param vars placeholder values.
 */
export function translate(lang: Lang, key: MessageKey, vars?: Vars): string {
  let s: string = DICTS[lang][key] ?? en[key];
  if (vars && typeof vars.n === "number" && s.includes("|")) {
    const [one, other] = s.split("|");
    s = (vars.n === 1 ? one : (other ?? one)) ?? s;
  }
  if (!vars) return s;
  return s.replace(/\{(\w+)\}/g, (m: string, k: string) => (k in vars ? String(vars[k]) : m));
}

/**
 * Whether a string is a known message key (used for server error codes).
 *
 * @param k candidate key.
 */
export function isMessageKey(k: string): k is MessageKey {
  return Object.prototype.hasOwnProperty.call(en, k);
}

/**
 * Narrows a stored or browser value to a language.
 *
 * @param stored saved preference, if any.
 * @param browser navigator.language.
 * @returns the saved language, else Vietnamese for a Vietnamese browser, else English.
 */
export function pickLang(stored: string | null | undefined, browser: string | undefined): Lang {
  if (stored === "en" || stored === "vi") return stored;
  return browser?.toLowerCase().startsWith("vi") ? "vi" : "en";
}

/** Reads the saved language; blocked storage falls back to the browser language. */
export function loadLang(): Lang {
  let stored: string | null = null;
  try {
    stored = localStorage.getItem(LANG_KEY);
  } catch (err) {
    console.warn("vaultdeck: language preference unavailable", { error: String(err) });
  }
  return pickLang(stored, typeof navigator === "undefined" ? undefined : navigator.language);
}

/**
 * Saves the language on this device; failures only cost persistence.
 *
 * @param lang language to save.
 */
export function saveLang(lang: Lang): void {
  try {
    localStorage.setItem(LANG_KEY, lang);
  } catch (err) {
    console.warn("vaultdeck: could not save language preference", { error: String(err) });
  }
}

/** Sets <html lang> so screen readers and hyphenation use the right language. */
export function applyLang(lang: Lang): void {
  document.documentElement.lang = lang;
}

/** What useT returns. */
export interface I18n {
  lang: Lang;
  /** BCP 47 locale for Intl formatting. */
  locale: string;
  t: TFn;
  setLang: (lang: Lang) => void;
}

/** English fallback so components also render outside the provider (e.g. isolated tests). */
const fallback: I18n = {
  lang: "en",
  locale: LOCALES.en,
  t: (key, vars) => translate("en", key, vars),
  setLang: () => undefined,
};

const I18nContext = createContext<I18n>(fallback);

/** Provides the interface language to the app, starting from the saved or browser language. */
export function I18nProvider({ children }: { children: ReactNode }) {
  const [lang, setLangState] = useState<Lang>(loadLang);
  const setLang = useCallback((l: Lang) => {
    saveLang(l);
    applyLang(l);
    setLangState(l);
  }, []);
  const value = useMemo<I18n>(
    () => ({ lang, locale: LOCALES[lang], t: (key, vars) => translate(lang, key, vars), setLang }),
    [lang, setLang],
  );
  return <I18nContext.Provider value={value}>{children}</I18nContext.Provider>;
}

/** Returns the current language, its locale, the translate function and a setter. */
export function useT(): I18n {
  return useContext(I18nContext);
}

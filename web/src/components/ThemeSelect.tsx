import { useState } from "react";
import { useT } from "../i18n";
import { THEMES, applyTheme, loadTheme, saveTheme } from "../lib/theme";
import type { ThemePref } from "../lib/theme";

/** Settings dropdown for the color theme: System, Light or Dark. Saved per device and applied immediately. */
export function ThemeSelect() {
  const { t } = useT();
  const [pref, setPref] = useState<ThemePref>(loadTheme);

  /**
   * Applies and saves the chosen preference.
   *
   * @param next preference picked in the dropdown.
   */
  const choose = (next: ThemePref) => {
    applyTheme(next);
    saveTheme(next);
    setPref(next);
  };

  return (
    <label>
      {t("settings.theme")}
      <select value={pref} onChange={(e) => choose(e.target.value as ThemePref)}>
        {THEMES.map((p) => (
          <option key={p} value={p}>
            {t(`theme.${p}`)}
          </option>
        ))}
      </select>
    </label>
  );
}

/**
 * Tracking rules, mirrored from the server's internal/source/match.go.
 * Both implementations must agree, so the test cases are shared in spirit.
 */

/** A deck source as returned by GET /api/ingest/sources. */
export interface SourceRule {
  id: string;
  deck_id: string;
  deck_name: string;
  path: string;
  kind: "file" | "folder";
  exclude: string[];
}

/**
 * Converts a simple glob (`*`, `?`, `[...]`) to a RegExp; `*` never crosses "/".
 *
 * @param glob pattern in Go path.Match syntax.
 * @returns an anchored regular expression.
 */
export function globToRegExp(glob: string): RegExp {
  let re = "";
  for (let i = 0; i < glob.length; i++) {
    const c = glob[i]!;
    if (c === "*") re += "[^/]*";
    else if (c === "?") re += "[^/]";
    else if (c === "[") {
      const end = glob.indexOf("]", i + 1);
      if (end === -1) {
        re += "\\[";
      } else {
        let cls = glob.slice(i + 1, end);
        if (cls.startsWith("^")) cls = "^" + cls.slice(1);
        re += "[" + cls.replace(/\\/g, "\\\\") + "]";
        i = end;
      }
    } else re += c.replace(/[.+^${}()|\\]/g, "\\$&");
  }
  return new RegExp("^" + re + "$");
}

/** Returns the last path segment. */
function baseName(p: string): string {
  const i = p.lastIndexOf("/");
  return i === -1 ? p : p.slice(i + 1);
}

/**
 * Reports whether notePath matches an exclude pattern.
 * "dir/" excludes that directory anywhere; other patterns are globs tested against
 * the full path and the base name.
 *
 * @param patterns exclude patterns.
 * @param notePath vault-relative path.
 */
export function isExcluded(patterns: readonly string[], notePath: string): boolean {
  for (const p of patterns) {
    if (p.endsWith("/")) {
      const dir = p.slice(0, -1);
      if (notePath.startsWith(dir + "/") || notePath.includes("/" + dir + "/")) return true;
      continue;
    }
    const re = globToRegExp(p);
    if (re.test(notePath) || re.test(baseName(notePath))) return true;
  }
  return false;
}

/** True for Markdown note paths. */
export function isMarkdown(p: string): boolean {
  return p.toLowerCase().endsWith(".md");
}

/**
 * Reports whether a rule selects notePath.
 *
 * @param rule the deck source.
 * @param notePath vault-relative path.
 * @param globalExcludes excludes from the server settings.
 */
export function matches(rule: SourceRule, notePath: string, globalExcludes: readonly string[]): boolean {
  if (rule.kind === "file") {
    return notePath === rule.path && !isExcluded(globalExcludes, notePath);
  }
  if (rule.path !== "" && !notePath.startsWith(rule.path + "/")) return false;
  if (!isMarkdown(notePath)) return false;
  const rel = rule.path === "" ? notePath : notePath.slice(rule.path.length + 1);
  return !isExcluded(globalExcludes, notePath) && !isExcluded(rule.exclude, rel);
}

/**
 * Reports whether any rule selects notePath.
 *
 * @param rules every rule of this vault.
 * @param notePath vault-relative path.
 * @param globalExcludes excludes from the server settings.
 */
export function isTracked(rules: readonly SourceRule[], notePath: string, globalExcludes: readonly string[]): boolean {
  return rules.some((r) => matches(r, notePath, globalExcludes));
}

const key = "sleeve-theme";
const dark = "(prefers-color-scheme: dark)";

/** Runs before the first paint, so that the page doesn't flash in the wrong theme. */
export const themeScript = `try{const t=localStorage.getItem("${key}");document.documentElement.dataset.theme=t==="light"||t==="dark"?t:matchMedia("${dark}").matches?"dark":"light"}catch{}`;

export function isDark(): boolean {
  return document.documentElement.dataset.theme === "dark";
}

/** Switches between light and dark and remembers the choice. */
export function toggleTheme(): "light" | "dark" {
  const next = isDark() ? "light" : "dark";
  document.documentElement.dataset.theme = next;
  try {
    localStorage.setItem(key, next);
  } catch {
    // Without storage the choice lasts until the page is reloaded.
  }
  return next;
}

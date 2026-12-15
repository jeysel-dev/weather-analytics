// Controle de tema claro/escuro sincronizado com [data-theme], localStorage
// e prefers-color-scheme, com notificação para redesenho de gráficos ECharts.

export type Theme = "light" | "dark";

const STORAGE_KEY = "weather-theme";

type ThemeListener = (theme: Theme) => void;
const listeners = new Set<ThemeListener>();

function readStoredTheme(): Theme | null {
  try {
    const saved = localStorage.getItem(STORAGE_KEY);
    if (saved === "light" || saved === "dark") return saved;
  } catch {
    // localStorage indisponível (modo privado restrito)
  }
  return null;
}

function systemTheme(): Theme {
  return window.matchMedia?.("(prefers-color-scheme: dark)").matches ? "dark" : "light";
}

export function getTheme(): Theme {
  const attr = document.documentElement.dataset.theme;
  if (attr === "dark" || attr === "light") return attr;
  return readStoredTheme() ?? systemTheme();
}

export function applyTheme(theme: Theme, persist: boolean): void {
  document.documentElement.dataset.theme = theme;
  if (persist) {
    try {
      localStorage.setItem(STORAGE_KEY, theme);
    } catch {
      // ignora erro de quota/privacidade
    }
  }
  syncToggleButton(theme);
  for (const listener of listeners) {
    listener(theme);
  }
}

export function toggleTheme(): Theme {
  const next: Theme = getTheme() === "dark" ? "light" : "dark";
  applyTheme(next, true);
  return next;
}

export function onThemeChange(listener: ThemeListener): () => void {
  listeners.add(listener);
  return () => {
    listeners.delete(listener);
  };
}

function syncToggleButton(theme: Theme): void {
  const btn = document.getElementById("theme-toggle");
  if (btn === null) return;
  const isDark = theme === "dark";
  btn.setAttribute("aria-pressed", String(isDark));
  btn.setAttribute(
    "aria-label",
    isDark ? "Mudar para tema claro" : "Mudar para tema escuro",
  );
  btn.setAttribute("title", isDark ? "Tema claro" : "Tema escuro");
  const label = btn.querySelector<HTMLElement>(".theme-toggle__label");
  if (label !== null) {
    label.textContent = isDark ? "Claro" : "Escuro";
  }
}

export function initThemeToggle(): void {
  const initial = getTheme();
  document.documentElement.dataset.theme = initial;
  syncToggleButton(initial);

  const btn = document.getElementById("theme-toggle");
  if (btn !== null) {
    btn.addEventListener("click", () => {
      toggleTheme();
    });
  }

  const mq = window.matchMedia?.("(prefers-color-scheme: dark)");
  mq?.addEventListener("change", (ev) => {
    if (readStoredTheme() === null) {
      applyTheme(ev.matches ? "dark" : "light", false);
    }
  });
}

// Helpers de DOM + tema unificado ECharts conectado aos tokens Material Design 3.

import * as echarts from "echarts";

import { getTheme, onThemeChange, type Theme } from "./theme";

const WEATHER_PALETTE_LIGHT = [
  "#1B5EB8",
  "#0284C7",
  "#15803D",
  "#D97706",
  "#DC2626",
  "#7C3AED",
  "#DB2777",
  "#0D9488",
];

const WEATHER_PALETTE_DARK = [
  "#9AC4FF",
  "#56CCF2",
  "#6EE7B7",
  "#FBBF24",
  "#F87171",
  "#C084FC",
  "#F472B6",
  "#2DD4BF",
];

function cssToken(name: string, fallback: string): string {
  const val = getComputedStyle(document.documentElement).getPropertyValue(name).trim();
  return val !== "" ? val : fallback;
}

function buildTheme(theme: Theme): Record<string, unknown> {
  const dark = theme === "dark";
  const onSurface = cssToken("--md-sys-color-on-surface", dark ? "#e6edf5" : "#111827");
  const onSurfaceVariant = cssToken(
    "--md-sys-color-on-surface-variant",
    dark ? "#9fb0c4" : "#475569",
  );
  const outlineVariant = cssToken(
    "--md-sys-color-outline-variant",
    dark ? "#2a3646" : "#d0dbe8",
  );
  const tooltipBg = cssToken(
    "--md-sys-color-surface-container-high",
    dark ? "#25303f" : "#e0e8f2",
  );
  const surfaceLowest = cssToken(
    "--md-sys-color-surface-container-lowest",
    dark ? "#0a0e13" : "#ffffff",
  );
  const fontFamily = cssToken(
    "--md-sys-typescale-font",
    '"Inter", system-ui, -apple-system, "Segoe UI", Roboto, sans-serif',
  );

  return {
    color: dark ? WEATHER_PALETTE_DARK : WEATHER_PALETTE_LIGHT,
    backgroundColor: "transparent",
    textStyle: {
      fontFamily,
      color: onSurfaceVariant,
      fontSize: 13,
    },
    title: {
      textStyle: { color: onSurface, fontSize: 15, fontWeight: 600 },
    },
    legend: {
      textStyle: { color: onSurfaceVariant, fontSize: 13 },
    },
    tooltip: {
      backgroundColor: tooltipBg,
      borderColor: outlineVariant,
      borderWidth: 1,
      textStyle: { color: onSurface, fontSize: 13 },
    },
    categoryAxis: {
      axisLine: { lineStyle: { color: outlineVariant } },
      axisTick: { lineStyle: { color: outlineVariant } },
      axisLabel: { color: onSurfaceVariant, fontSize: 13 },
      nameTextStyle: { color: onSurfaceVariant, fontSize: 13 },
      splitLine: { lineStyle: { color: outlineVariant } },
    },
    valueAxis: {
      axisLine: { show: false },
      axisTick: { show: false },
      axisLabel: { color: onSurfaceVariant, fontSize: 13 },
      nameTextStyle: { color: onSurfaceVariant, fontSize: 13 },
      splitLine: { lineStyle: { color: outlineVariant, type: "dashed" } },
    },
    timeAxis: {
      axisLine: { lineStyle: { color: outlineVariant } },
      axisTick: { lineStyle: { color: outlineVariant } },
      axisLabel: { color: onSurfaceVariant, fontSize: 13 },
      nameTextStyle: { color: onSurfaceVariant, fontSize: 13 },
      splitLine: { lineStyle: { color: outlineVariant, type: "dashed" } },
    },
    visualMap: {
      textStyle: { color: onSurfaceVariant, fontSize: 13 },
    },
    map: {
      itemStyle: {
        areaColor: surfaceLowest,
        borderColor: outlineVariant,
      },
    },
  };
}

function registerActiveTheme(theme: Theme): string {
  const name = theme === "dark" ? "weather-m3-dark" : "weather-m3-light";
  echarts.registerTheme(name, buildTheme(theme));
  return name;
}

export function byId<T extends HTMLElement>(id: string): T | null {
  return document.getElementById(id) as T | null;
}

export function toggle(node: HTMLElement | null, visible: boolean): void {
  if (node !== null) node.hidden = !visible;
}

export function toggleId(id: string, visible: boolean): void {
  toggle(byId(id), visible);
}

export function setText(id: string, text: string): void {
  const node = byId(id);
  if (node !== null) {
    node.hidden = false;
    node.textContent = text;
  }
}

interface StoredChartOption {
  option: Parameters<echarts.ECharts["setOption"]>[0];
  notMerge?: boolean;
}

const trackedCharts = new Set<string>();
const lastOptions = new Map<string, StoredChartOption>();
let resizeListenerBound = false;
let themeSyncBound = false;

function bindOptionCapture(id: string, chart: echarts.ECharts): void {
  const origSetOption = chart.setOption.bind(chart);
  chart.setOption = ((
    option: Parameters<echarts.ECharts["setOption"]>[0],
    notMerge?: boolean | echarts.SetOptionOpts,
    lazyUpdate?: boolean,
  ) => {
    lastOptions.set(id, {
      option,
      notMerge: typeof notMerge === "boolean" ? notMerge : true,
    });
    return origSetOption(option, notMerge as boolean, lazyUpdate);
  }) as echarts.ECharts["setOption"];
}

function ensureGlobalChartListeners(): void {
  if (!resizeListenerBound) {
    resizeListenerBound = true;
    window.addEventListener("resize", () => {
      for (const id of trackedCharts) {
        const el = document.getElementById(id);
        if (el !== null) echarts.getInstanceByDom(el)?.resize();
      }
    });
  }

  if (!themeSyncBound) {
    themeSyncBound = true;
    onThemeChange((theme) => {
      const themeName = registerActiveTheme(theme);
      for (const id of trackedCharts) {
        const el = document.getElementById(id);
        if (el === null) continue;
        const existing = echarts.getInstanceByDom(el);
        if (existing === undefined) continue;
        const saved = lastOptions.get(id);
        existing.dispose();
        const fresh = echarts.init(el, themeName);
        bindOptionCapture(id, fresh);
        if (saved !== undefined) {
          fresh.setOption(saved.option, saved.notMerge ?? true);
        }
        requestAnimationFrame(() => fresh.resize());
      }
    });
  }
}

export function chartFor(id: string): echarts.ECharts | null {
  const container = document.getElementById(id);
  if (container === null) return null;

  ensureGlobalChartListeners();
  trackedCharts.add(id);

  let chart = echarts.getInstanceByDom(container);
  if (chart === undefined) {
    const themeName = registerActiveTheme(getTheme());
    chart = echarts.init(container, themeName);
    bindOptionCapture(id, chart);
  }

  requestAnimationFrame(() => chart.resize());
  return chart;
}

export function clearChart(id: string): void {
  lastOptions.delete(id);
  const container = document.getElementById(id);
  if (container === null) return;
  echarts.getInstanceByDom(container)?.clear();
}

// Abas acessíveis: botões `.tab-btn[data-tab]` + painéis `#tab-<nome>`.
export function initTabs(onShow?: (name: string) => void): void {
  const buttons = Array.from(document.querySelectorAll<HTMLButtonElement>(".tab-btn"));
  const names = buttons.map((b) => b.dataset.tab).filter((n): n is string => n !== undefined);
  for (const btn of buttons) {
    btn.addEventListener("click", () => {
      const target = btn.dataset.tab;
      if (target === undefined) return;
      for (const other of buttons) other.setAttribute("aria-selected", String(other === btn));
      for (const name of names) toggleId(`tab-${name}`, name === target);
      if (onShow !== undefined) onShow(target);
    });
  }
}

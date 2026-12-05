// Helpers de DOM + tema unificado ECharts (Light/Dark) compartilhados pelas páginas.

import * as echarts from "echarts";

const WEATHER_PALETTE = [
  "#2563EB",
  "#0EA5E9",
  "#10B981",
  "#F59E0B",
  "#EF4444",
  "#8B5CF6",
  "#EC4899",
  "#14B8A6",
];

function buildTheme(dark: boolean): Record<string, unknown> {
  const text = dark ? "#94A3B8" : "#475569";
  const title = dark ? "#F8FAFC" : "#0F172A";
  const line = dark ? "#1E293B" : "#E2E8F0";
  const tooltipBg = dark ? "#0F172A" : "#FFFFFF";
  const tooltipBorder = dark ? "#334155" : "#E2E8F0";
  return {
    color: WEATHER_PALETTE,
    backgroundColor: "transparent",
    textStyle: {
      fontFamily: '"Inter", system-ui, -apple-system, "Segoe UI", Roboto, sans-serif',
      color: text,
    },
    title: { textStyle: { color: title } },
    legend: { textStyle: { color: text } },
    tooltip: {
      backgroundColor: tooltipBg,
      borderColor: tooltipBorder,
      borderWidth: 1,
      textStyle: { color: title, fontSize: 13 },
    },
    categoryAxis: {
      axisLine: { lineStyle: { color: line } },
      axisTick: { lineStyle: { color: line } },
      axisLabel: { color: text },
      splitLine: { lineStyle: { color: line } },
    },
    valueAxis: {
      axisLine: { show: false },
      axisTick: { show: false },
      axisLabel: { color: text },
      nameTextStyle: { color: text },
      splitLine: { lineStyle: { color: line, type: "dashed" } },
    },
    timeAxis: {
      axisLine: { lineStyle: { color: line } },
      axisTick: { lineStyle: { color: line } },
      axisLabel: { color: text },
      splitLine: { lineStyle: { color: line, type: "dashed" } },
    },
    visualMap: {
      textStyle: { color: text },
    },
  };
}

let themesRegistered = false;
function currentThemeName(): string {
  if (!themesRegistered) {
    echarts.registerTheme("weather-light", buildTheme(false));
    echarts.registerTheme("weather-dark", buildTheme(true));
    themesRegistered = true;
  }
  return window.matchMedia?.("(prefers-color-scheme: dark)").matches
    ? "weather-dark"
    : "weather-light";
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

const resizeBound = new Set<string>();

export function chartFor(id: string): echarts.ECharts | null {
  const container = document.getElementById(id);
  if (container === null) return null;
  const chart =
    echarts.getInstanceByDom(container) ?? echarts.init(container, currentThemeName());
  requestAnimationFrame(() => chart.resize());
  if (!resizeBound.has(id)) {
    resizeBound.add(id);
    window.addEventListener("resize", () => chart.resize());
  }
  return chart;
}

export function clearChart(id: string): void {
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

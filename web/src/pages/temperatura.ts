// Página Temperatura (spec 007) — migração de streamlit/pages/1_Temperatura.py.
//
// 3 blocos lendo /api/v1/temperatura/*:
//   - Rankings quente/frio (janela `days`, sensível a `meso`)   -> /rankings
//   - Tendência média por macrorregião (janela `days`)           -> /tendencia-mesorregiao
//   - Heatmap de anomalia térmica (janela `days`, ignora `meso`) -> /anomalia
//
// Lista de macrorregiões e caption de data vêm da camada de referência
// (spec 014): /api/v1/ref/mesorregioes e /api/v1/ref/daily-meta.

import * as echarts from "echarts";

import { fmt1, formatarDataISO } from "../format";
import { byId, chartFor, setText, toggle } from "../ui";

interface RankingItem {
  city_name: string;
  mesoregion: string | null;
  media: number | null;
}
interface RankingsResponse {
  quentes: RankingItem[];
  frios: RankingItem[];
}
interface TendenciaRow {
  date: string;
  mesoregion: string | null;
  temp_avg: number | null;
}
interface AnomaliaRow {
  date: string;
  mesoregion: string | null;
  anomaly: number | null;
}
interface MapaRow {
  city_name: string;
  mesoregion: string | null;
  altitude_m: number | null;
  temp_avg: number | null;
  temp_max: number | null;
  temp_min: number | null;
  precip_total: number | null;
}

type MetricaMapa = "temp_avg" | "temp_max" | "temp_min" | "precip_total";

const MAPA_META: Record<MetricaMapa, { label: string; unit: string; colors: string[] }> = {
  temp_avg: { label: "Temp. média", unit: "°C", colors: ["#2166ac", "#92c5de", "#fddbc7", "#f4a582", "#b2182b"] },
  temp_max: { label: "Temp. máx. média", unit: "°C", colors: ["#fee0d2", "#fc9272", "#ef3b2c", "#a50f15"] },
  temp_min: { label: "Temp. mín. média", unit: "°C", colors: ["#08306b", "#4292c6", "#9ecae1", "#deebf7"] },
  precip_total: { label: "Chuva acumulada", unit: "mm", colors: ["#f7fbff", "#6baed6", "#2171b5", "#08306b"] },
};

let scMapaRegistrado = false;
let ultimoMapaRows: MapaRow[] = [];

const tempFormatter = (value: unknown): string =>
  `${fmt1(typeof value === "number" ? value : Number(value))}°C`;

// ── Filtros de referência ───────────────────────────────────────────────────
async function popularMesorregioes(select: HTMLSelectElement): Promise<void> {
  const resposta = await fetch("/api/v1/ref/mesorregioes");
  if (!resposta.ok) return;
  const mesos = (await resposta.json()) as string[];
  for (const meso of mesos) {
    const opt = document.createElement("option");
    opt.value = meso;
    opt.textContent = meso;
    select.appendChild(opt);
  }
}

async function carregarCaption(): Promise<void> {
  const resposta = await fetch("/api/v1/ref/daily-meta");
  if (!resposta.ok) {
    setText("temp-erro", `Erro ao carregar metadados (HTTP ${resposta.status})`);
    return;
  }
  const meta = (await resposta.json()) as { min_date: string | null; max_date: string | null };
  if (meta.max_date === null) {
    setText("temp-erro", "Sem dados climáticos disponíveis.");
    return;
  }
  setText("temp-caption", `Dados disponíveis até ${formatarDataISO(meta.max_date)}`);
}

// ── Rankings ────────────────────────────────────────────────────────────────
function renderRanking(
  id: string,
  emptyId: string,
  items: RankingItem[],
  eixoNome: string,
  cores: [string, string],
): void {
  const chart = chartFor(id);
  if (chart === null) return;
  const validos = items.filter((r) => typeof r.media === "number");
  if (validos.length === 0) {
    toggle(byId(emptyId), true);
    chart.clear();
    return;
  }
  toggle(byId(emptyId), false);
  // Streamlit usa yaxis autorange="reversed" (maior valor no topo). O eixo
  // de categoria do ECharts desenha de baixo p/ cima — invertendo a ordem
  // das linhas o 1º item (já ordenado pelo backend) fica no topo.
  const linhas = [...validos].reverse();
  const valores = linhas.map((r) => r.media as number);
  chart.setOption(
    {
      tooltip: { trigger: "axis", axisPointer: { type: "shadow" }, valueFormatter: tempFormatter },
      grid: { left: 8, right: 64, top: 8, bottom: 8, containLabel: true },
      visualMap: {
        show: false,
        min: Math.min(...valores),
        max: Math.max(...valores),
        inRange: { color: cores },
      },
      xAxis: { type: "value", name: eixoNome },
      yAxis: { type: "category", data: linhas.map((r) => r.city_name) },
      series: [
        {
          type: "bar",
          data: valores,
          label: {
            show: true,
            position: "right",
            formatter: (p: { value: unknown }) => tempFormatter(p.value),
          },
        },
      ],
    },
    true,
  );
}

// ── Tendência por macrorregião ───────────────────────────────────────────────
function renderTendencia(rows: TendenciaRow[]): void {
  const chart = chartFor("chart-tendencia");
  if (chart === null) return;
  if (rows.length === 0) {
    toggle(byId("msg-tendencia-vazio"), true);
    chart.clear();
    return;
  }
  toggle(byId("msg-tendencia-vazio"), false);
  const datas = [...new Set(rows.map((r) => r.date))].sort();
  const porMeso = new Map<string, Map<string, number | null>>();
  for (const r of rows) {
    const nome = r.mesoregion ?? "—";
    let m = porMeso.get(nome);
    if (m === undefined) {
      m = new Map();
      porMeso.set(nome, m);
    }
    m.set(r.date, r.temp_avg);
  }
  chart.setOption(
    {
      tooltip: { trigger: "axis", valueFormatter: tempFormatter },
      legend: { top: 0, type: "scroll" },
      grid: { left: 52, right: 16, top: 40, bottom: 32 },
      xAxis: { type: "category", data: datas.map(formatarDataISO) },
      yAxis: { type: "value", name: "°C" },
      series: [...porMeso].map(([nome, valores]) => ({
        name: nome,
        type: "line",
        showSymbol: false,
        data: datas.map((d) => valores.get(d) ?? null),
      })),
    },
    true,
  );
}

// ── Heatmap de anomalia ─────────────────────────────────────────────────────
function renderAnomalia(rows: AnomaliaRow[]): void {
  const chart = chartFor("chart-anomalia");
  if (chart === null) return;
  if (rows.length === 0) {
    toggle(byId("msg-anomalia-vazio"), true);
    chart.clear();
    return;
  }
  toggle(byId("msg-anomalia-vazio"), false);
  const datas = [...new Set(rows.map((r) => r.date))].sort();
  const mesos = [...new Set(rows.map((r) => r.mesoregion ?? "—"))].sort();
  const data = rows.map((r) => [
    datas.indexOf(r.date),
    mesos.indexOf(r.mesoregion ?? "—"),
    r.anomaly,
  ]);
  const maxAbs = Math.max(...rows.map((r) => Math.abs(r.anomaly ?? 0)), 0.1);
  chart.setOption(
    {
      tooltip: {
        position: "top",
        formatter: (p: { value: [number, number, number | null] }) =>
          `${mesos[p.value[1]]} · ${formatarDataISO(datas[p.value[0]])}: ${fmt1(p.value[2] ?? null)}°C`,
      },
      grid: { left: 140, right: 16, top: 8, bottom: 60, containLabel: true },
      xAxis: { type: "category", data: datas.map(formatarDataISO), splitArea: { show: true } },
      yAxis: { type: "category", data: mesos, splitArea: { show: true } },
      visualMap: {
        min: -maxAbs,
        max: maxAbs,
        calculable: true,
        orient: "horizontal",
        left: "center",
        bottom: 0,
        inRange: { color: ["#2166ac", "#4393c3", "#f7f7f7", "#d6604d", "#b2182b"] },
        text: ["+ quente", "+ frio"],
      },
      series: [{ type: "heatmap", data }],
    },
    true,
  );
}

// ── Orquestração ────────────────────────────────────────────────────────────
function clampDias(raw: string): number {
  const n = Number.parseInt(raw, 10);
  if (Number.isNaN(n)) return 7;
  return Math.min(90, Math.max(7, n));
}

async function carregarRankings(meso: string, days: number): Promise<void> {
  setText("quentes-titulo", `Municípios mais quentes — últimos ${days} dias`);
  setText("frios-titulo", `Municípios mais frios — últimos ${days} dias`);
  const params = new URLSearchParams({ days: String(days) });
  if (meso !== "Todas") params.set("meso", meso);
  const resposta = await fetch(`/api/v1/temperatura/rankings?${params.toString()}`);
  if (!resposta.ok) {
    setText("temp-erro", `Erro ao carregar rankings (HTTP ${resposta.status})`);
    return;
  }
  toggle(byId("temp-erro"), false);
  const dados = (await resposta.json()) as RankingsResponse;
  renderRanking("chart-quentes", "msg-quentes-vazio", dados.quentes, "Temp Máx Média (°C)", [
    "#fee0d2",
    "#a50f15",
  ]);
  renderRanking("chart-frios", "msg-frios-vazio", dados.frios, "Temp Mín Média (°C)", [
    "#08306b",
    "#deebf7",
  ]);
}

async function carregarTendencia(meso: string, days: number): Promise<void> {
  setText("tendencia-titulo", `Temperatura média por macrorregião — últimos ${days} dias`);
  const params = new URLSearchParams({ days: String(days) });
  if (meso !== "Todas") params.set("meso", meso);
  const resposta = await fetch(`/api/v1/temperatura/tendencia-mesorregiao?${params.toString()}`);
  if (!resposta.ok) {
    setText("temp-erro", `Erro ao carregar tendência (HTTP ${resposta.status})`);
    return;
  }
  const dados = (await resposta.json()) as { rows: TendenciaRow[] };
  renderTendencia(dados.rows);
}

async function carregarAnomalia(days: number): Promise<void> {
  setText("anomalia-titulo", `Anomalia térmica por macrorregião — últimos ${days} dias`);
  const resposta = await fetch(`/api/v1/temperatura/anomalia?days=${days}`);
  if (!resposta.ok) {
    setText("temp-erro", `Erro ao carregar anomalia (HTTP ${resposta.status})`);
    return;
  }
  const dados = (await resposta.json()) as { rows: AnomaliaRow[] };
  renderAnomalia(dados.rows);
}

async function garantirMapaSC(): Promise<boolean> {
  if (scMapaRegistrado) return true;
  const resp = await fetch("/static/api/sc-municipios.geojson");
  if (!resp.ok) return false;
  const geo = (await resp.json()) as Parameters<typeof echarts.registerMap>[1];
  echarts.registerMap("SC", geo);
  scMapaRegistrado = true;
  return true;
}

function renderMapa(rows: MapaRow[], metrica: MetricaMapa): void {
  const chart = chartFor("chart-mapa-sc");
  if (chart === null) return;
  if (rows.length === 0) {
    toggle(byId("msg-mapa-vazio"), true);
    chart.clear();
    return;
  }
  toggle(byId("msg-mapa-vazio"), false);

  const meta = MAPA_META[metrica];
  const valores = rows
    .map((r) => r[metrica])
    .filter((v): v is number => typeof v === "number");
  const minVal = valores.length > 0 ? Math.min(...valores) : 0;
  const maxVal = valores.length > 0 ? Math.max(...valores) : 1;
  const porCidade = new Map(rows.map((r) => [r.city_name, r]));

  chart.setOption(
    {
      tooltip: {
        trigger: "item",
        formatter: (p: { name: string }) => {
          const row = porCidade.get(p.name);
          if (!row) return `${p.name}: sem dados`;
          return [
            `<strong>${row.city_name}</strong> (${row.mesoregion ?? "—"})`,
            `Temp. média: ${fmt1(row.temp_avg)} °C`,
            `Máx / Mín: ${fmt1(row.temp_max)} / ${fmt1(row.temp_min)} °C`,
            `Chuva acumulada: ${fmt1(row.precip_total)} mm`,
          ].join("<br/>");
        },
      },
      visualMap: {
        min: minVal,
        max: maxVal === minVal ? minVal + 1 : maxVal,
        calculable: true,
        orient: "horizontal",
        left: "center",
        bottom: 4,
        text: [`${fmt1(maxVal)} ${meta.unit}`, `${fmt1(minVal)} ${meta.unit}`],
        inRange: { color: meta.colors },
      },
      series: [
        {
          name: meta.label,
          type: "map",
          map: "SC",
          roam: true,
          emphasis: { label: { show: false }, itemStyle: { areaColor: "#fbbf24" } },
          data: rows.map((r) => ({ name: r.city_name, value: r[metrica] })),
        },
      ],
    },
    true,
  );
}

function renderAltitude(rows: MapaRow[], days: number): void {
  setText("altitude-titulo", `Correlação Altitude × Temperatura média — últimos ${days} dias`);
  const chart = chartFor("chart-altitude");
  if (chart === null) return;
  const validos = rows.filter(
    (r) => typeof r.altitude_m === "number" && r.altitude_m > 0 && typeof r.temp_avg === "number",
  );
  if (validos.length === 0) {
    toggle(byId("msg-altitude-vazio"), true);
    chart.clear();
    return;
  }
  toggle(byId("msg-altitude-vazio"), false);

  const porMeso = new Map<string, Array<{ name: string; value: [number, number] }>>();
  for (const r of validos) {
    const m = r.mesoregion ?? "Outra";
    let list = porMeso.get(m);
    if (list === undefined) {
      list = [];
      porMeso.set(m, list);
    }
    list.push({ name: r.city_name, value: [r.altitude_m as number, r.temp_avg as number] });
  }

  chart.setOption(
    {
      tooltip: {
        trigger: "item",
        formatter: (p: { name: string; seriesName: string; value: [number, number] }) =>
          `<strong>${p.name}</strong> (${p.seriesName})<br/>Altitude: ${Math.round(p.value[0])} m<br/>Temp. média: ${fmt1(p.value[1])} °C`,
      },
      legend: { top: 0, type: "scroll" },
      grid: { left: 52, right: 24, top: 44, bottom: 40 },
      xAxis: { type: "value", name: "Altitude (m)", nameLocation: "middle", nameGap: 24 },
      yAxis: { type: "value", name: "Temp. média (°C)", scale: true },
      series: [...porMeso.entries()].map(([meso, data]) => ({
        name: meso,
        type: "scatter",
        symbolSize: 8,
        data,
      })),
    },
    true,
  );
}

async function carregarMapa(days: number, metrica: MetricaMapa): Promise<void> {
  setText("mapa-titulo", `Mapa climático de Santa Catarina — últimos ${days} dias`);
  const [ok, resposta] = await Promise.all([
    garantirMapaSC(),
    fetch(`/api/v1/temperatura/mapa?days=${days}`),
  ]);
  if (!ok || !resposta.ok) {
    toggle(byId("msg-mapa-vazio"), true);
    return;
  }
  const dados = (await resposta.json()) as { rows: MapaRow[] };
  ultimoMapaRows = dados.rows;
  renderMapa(ultimoMapaRows, metrica);
  renderAltitude(ultimoMapaRows, days);
}

function carregar(meso: string, days: number, metrica: MetricaMapa): void {
  void carregarMapa(days, metrica);
  void carregarRankings(meso, days);
  void carregarTendencia(meso, days);
  void carregarAnomalia(days);
}

export function initTemperatura(): void {
  const select = byId<HTMLSelectElement>("filtro-mesorregiao");
  const diasInput = byId<HTMLInputElement>("filtro-dias");
  const metricaSelect = byId<HTMLSelectElement>("filtro-metrica-mapa");
  if (select === null || diasInput === null) return;

  const getMetrica = (): MetricaMapa =>
    ((metricaSelect?.value ?? "temp_avg") as MetricaMapa);

  void carregarCaption();
  void popularMesorregioes(select).then(() =>
    carregar(select.value, clampDias(diasInput.value), getMetrica()),
  );

  const rerender = (): void => carregar(select.value, clampDias(diasInput.value), getMetrica());
  select.addEventListener("change", rerender);
  diasInput.addEventListener("change", rerender);
  metricaSelect?.addEventListener("change", () => {
    if (ultimoMapaRows.length > 0) renderMapa(ultimoMapaRows, getMetrica());
  });
}

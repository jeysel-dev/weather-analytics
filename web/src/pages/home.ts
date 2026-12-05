// Página Home ("/") — KPIs, extremos 30d, sazonalidade (dim_datas) e observabilidade do pipeline.

import { fmt1, formatarDataISO } from "../format";
import { renderTable } from "../table";
import { byId, setText } from "../ui";

interface ExtremoRow {
  indicador: string;
  valor: number | null;
  city_name: string | null;
  date: string | null;
}

interface SazonalRow {
  estacao: string;
  temp_max_media: number | null;
  temp_media: number | null;
  temp_min_media: number | null;
  amplitude_media: number | null;
  precip_media_dia: number | null;
}

interface PipelineHealth {
  last_date: string | null;
  last_extracted_at: string | null;
  cities_on_last_date: number;
  total_expected_cities: number;
  total_daily_rows: number;
}

function diasEntre(iso1: string, iso2: string): number {
  const a = new Date(`${iso1}T00:00:00Z`).getTime();
  const b = new Date(`${iso2}T00:00:00Z`).getTime();
  return Math.round((b - a) / 86_400_000);
}

export function initHome(): void {
  void (async () => {
    const [cidadesResp, mesosResp, metaResp, extremosResp, sazonalResp, healthResp] =
      await Promise.all([
        fetch("/api/v1/ref/cidades"),
        fetch("/api/v1/ref/mesorregioes"),
        fetch("/api/v1/ref/daily-meta"),
        fetch("/api/v1/relatorio-extremos/dados?dias=30"),
        fetch("/api/v1/temperatura/sazonal"),
        fetch("/api/v1/ref/pipeline-health"),
      ]);

    if (cidadesResp.ok) {
      setText("kpi-municipios", String(((await cidadesResp.json()) as string[]).length));
    }
    if (mesosResp.ok) {
      setText("kpi-mesorregioes", String(((await mesosResp.json()) as string[]).length));
    }
    if (metaResp.ok) {
      const meta = (await metaResp.json()) as { min_date: string | null; max_date: string | null };
      if (meta.min_date !== null && meta.max_date !== null) {
        setText("kpi-dias-historico", String(diasEntre(meta.min_date, meta.max_date)));
        setText("kpi-ultima-atualizacao", formatarDataISO(meta.max_date));
      }
    }
    if (extremosResp.ok) {
      const tabela = byId<HTMLTableElement>("tabela-home-extremos");
      const data = (await extremosResp.json()) as { rows: ExtremoRow[] };
      if (tabela !== null && data.rows.length > 0) {
        renderTable(
          tabela,
          data.rows.map((r) => ({
            cells: [
              r.indicador,
              fmt1(r.valor),
              r.city_name ?? "—",
              r.date !== null ? formatarDataISO(r.date) : "—",
            ],
          })),
        );
      }
    }
    if (sazonalResp.ok) {
      const tabela = byId<HTMLTableElement>("tabela-home-sazonal");
      const data = (await sazonalResp.json()) as { rows: SazonalRow[] };
      if (tabela !== null && data.rows.length > 0) {
        renderTable(
          tabela,
          data.rows.map((r) => ({
            cells: [
              r.estacao,
              fmt1(r.temp_max_media),
              fmt1(r.temp_media),
              fmt1(r.temp_min_media),
              fmt1(r.amplitude_media),
              fmt1(r.precip_media_dia),
            ],
          })),
        );
      }
    }
    if (healthResp.ok) {
      const h = (await healthResp.json()) as PipelineHealth;
      if (h.total_expected_cities > 0 && h.last_date !== null) {
        const pct = ((h.cities_on_last_date / h.total_expected_cities) * 100).toFixed(1);
        setText(
          "home-pipeline-health",
          `Cobertura no último dia (${formatarDataISO(h.last_date)}): ` +
            `${h.cities_on_last_date}/${h.total_expected_cities} municípios (${pct}%) · ` +
            `${h.total_daily_rows.toLocaleString("pt-BR")} registros diários consolidados no BigQuery.`,
        );
      }
    }
  })();
}

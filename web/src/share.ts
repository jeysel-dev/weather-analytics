// Compartilhar no WhatsApp + Exportar CSV + estado dos filtros na URL.

import { exportTableCSV } from "./table";

let csvBound = false;

function bindCsvButton(): void {
  if (csvBound) return;
  const btn = document.getElementById("btn-exportar-csv");
  if (btn === null) return;
  csvBound = true;
  btn.addEventListener("click", () => {
    const table = document.querySelector<HTMLTableElement>(".data-table table:not([hidden])");
    if (table === null) return;
    const slug = document.body.dataset.page ?? "relatorio";
    exportTableCSV(table, `weather-analytics-${slug}.csv`);
  });
}

export function lerURL(): URLSearchParams {
  return new URLSearchParams(window.location.search);
}

export function escreverURL(params: URLSearchParams): void {
  const qs = params.toString();
  window.history.replaceState(null, "", qs === "" ? window.location.pathname : `?${qs}`);
}

export function compartilharWhatsapp(resumo: string, params: URLSearchParams): void {
  const botao = document.getElementById("btn-compartilhar") as HTMLAnchorElement | null;
  if (botao !== null) {
    const qs = params.toString();
    const url = `${window.location.origin}${window.location.pathname}${qs === "" ? "" : `?${qs}`}`;
    const msg = `${resumo}\nVeja o relatório completo: ${url}`;
    botao.href = `https://wa.me/?text=${encodeURIComponent(msg)}`;
    botao.hidden = false;
  }
  const csvBtn = document.getElementById("btn-exportar-csv");
  if (csvBtn !== null) {
    bindCsvButton();
    csvBtn.hidden = false;
  }
}

export function esconderCompartilhar(): void {
  const botao = document.getElementById("btn-compartilhar");
  if (botao !== null) botao.hidden = true;
  const csvBtn = document.getElementById("btn-exportar-csv");
  if (csvBtn !== null) csvBtn.hidden = true;
}

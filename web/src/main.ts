// Entrypoint do frontend (Vite + TypeScript).
// Dispatch por página: `document.body.dataset.page` (definido em layout.html
// a partir de PAGES em api/app/main.py) seleciona o módulo de render.

import "tom-select/dist/css/tom-select.css";
import "./style.css";

import { initNavSubmenu, initNavbarToggle } from "./nav";
import { initAlertas } from "./pages/alertas";
import { initCidades } from "./pages/cidades";
import { initComparativo } from "./pages/comparativo";
import { initHome } from "./pages/home";
import { initHorario } from "./pages/horario";
import { initPrecipitacao } from "./pages/precipitacao";
import { initRelatorioCidade } from "./pages/relatorio-cidade";
import { initRelatorioMacrorregiao } from "./pages/relatorio-macrorregiao";
import { initRelatorioMensal } from "./pages/relatorio-mensal";
import { initTemperatura } from "./pages/temperatura";

const page = document.body.dataset.page;

const DISPATCH: Record<string, () => void> = {
  home: initHome,
  temperatura: initTemperatura,
  precipitacao: initPrecipitacao,
  alertas: initAlertas,
  horario: initHorario,
  cidades: initCidades,
  comparativo: initComparativo,
  "relatorio-cidade": initRelatorioCidade,
  "relatorio-mensal": initRelatorioMensal,
  "relatorio-macrorregiao": initRelatorioMacrorregiao,
};

initNavbarToggle();
initNavSubmenu();

if (page !== undefined && page in DISPATCH) {
  DISPATCH[page]();
}

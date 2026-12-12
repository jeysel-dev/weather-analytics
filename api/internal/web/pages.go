package web

import "sort"

// Page define uma rota de página SSR e seu item de menu (fonte única — spec 006/017).
type Page struct {
	Path         string
	Template     string
	PageID       string
	MenuLabel    string
	MenuIcon     string
	MenuPosition int
	MenuGroup    string // vazio = item de topo; preenchido = submenu (ex.: "Relatórios")
}

// MenuItem representa um item na barra de navegação: página de topo (Children vazio)
// ou submenu (IsGroup == true com Children ordenados).
type MenuItem struct {
	IsGroup      bool
	Label        string
	Page         Page
	Children     []Page
	MenuPosition int
}

// Pages é a estrutura central de páginas do dashboard.
var Pages = []Page{
	{
		Path:         "/",
		Template:     "home.html",
		PageID:       "home",
		MenuLabel:    "Início",
		MenuIcon:     "sun-cloud",
		MenuPosition: 0,
	},
	{
		Path:         "/temperatura",
		Template:     "temperatura.html",
		PageID:       "temperatura",
		MenuLabel:    "Temperatura",
		MenuIcon:     "thermometer",
		MenuPosition: 1,
	},
	{
		Path:         "/precipitacao",
		Template:     "precipitacao.html",
		PageID:       "precipitacao",
		MenuLabel:    "Precipitação",
		MenuIcon:     "cloud-rain",
		MenuPosition: 2,
	},
	{
		Path:         "/alertas",
		Template:     "alertas.html",
		PageID:       "alertas",
		MenuLabel:    "Alertas",
		MenuIcon:     "alert-triangle",
		MenuPosition: 3,
	},
	{
		Path:         "/horario",
		Template:     "horario.html",
		PageID:       "horario",
		MenuLabel:    "Horário",
		MenuIcon:     "clock",
		MenuPosition: 4,
	},
	{
		Path:         "/cidades",
		Template:     "cidades.html",
		PageID:       "cidades",
		MenuLabel:    "Cidades",
		MenuIcon:     "building",
		MenuPosition: 5,
	},
	{
		Path:         "/comparativo",
		Template:     "comparativo.html",
		PageID:       "comparativo",
		MenuLabel:    "Comparativo",
		MenuIcon:     "git-compare",
		MenuPosition: 6,
	},
	{
		Path:         "/relatorio-cidade",
		Template:     "relatorio-cidade.html",
		PageID:       "relatorio-cidade",
		MenuLabel:    "Relatório por Cidade",
		MenuIcon:     "file-text",
		MenuPosition: 7,
		MenuGroup:    "Relatórios",
	},
	{
		Path:         "/relatorio-mensal",
		Template:     "relatorio-mensal.html",
		PageID:       "relatorio-mensal",
		MenuLabel:    "Consolidado Mensal",
		MenuIcon:     "calendar",
		MenuPosition: 8,
		MenuGroup:    "Relatórios",
	},
	{
		Path:         "/relatorio-macrorregiao",
		Template:     "relatorio-macrorregiao.html",
		PageID:       "relatorio-macrorregiao",
		MenuLabel:    "Por Macrorregião",
		MenuIcon:     "map",
		MenuPosition: 9,
		MenuGroup:    "Relatórios",
	},
}

// LegacyStreamlitRedirects mapeia URLs antigas do Streamlit para as novas rotas (308 — spec 015).
var LegacyStreamlitRedirects = map[string]string{
	"/Temperatura":          "/temperatura",
	"/Precipitacao":         "/precipitacao",
	"/Alertas":              "/alertas",
	"/Cidades":              "/cidades",
	"/Comparativo":          "/comparativo",
	"/Relatorio_por_Cidade": "/relatorio-cidade",
	"/Horario":              "/horario",
}

// ConsolidatedReportRedirects mapeia relatórios consolidados para suas páginas (308 — ADR-002).
var ConsolidatedReportRedirects = map[string]string{
	"/relatorio-extremos":        "/",
	"/relatorio-chuva-acumulada": "/precipitacao",
	"/relatorio-horario":         "/horario",
}

// BuildMenu achata Pages na árvore de navegação ordenada por MenuPosition (spec 017).
func BuildMenu(pages []Page) []MenuItem {
	sorted := make([]Page, len(pages))
	copy(sorted, pages)
	sort.Slice(sorted, func(i, j int) bool {
		return sorted[i].MenuPosition < sorted[j].MenuPosition
	})

	var top []MenuItem
	groups := make(map[string][]Page)
	var groupOrder []string

	for _, p := range sorted {
		if p.MenuGroup == "" {
			top = append(top, MenuItem{
				IsGroup:      false,
				Page:         p,
				MenuPosition: p.MenuPosition,
			})
		} else {
			if _, exists := groups[p.MenuGroup]; !exists {
				groupOrder = append(groupOrder, p.MenuGroup)
			}
			groups[p.MenuGroup] = append(groups[p.MenuGroup], p)
		}
	}

	for _, label := range groupOrder {
		children := groups[label]
		minPos := children[0].MenuPosition
		for _, c := range children[1:] {
			if c.MenuPosition < minPos {
				minPos = c.MenuPosition
			}
		}
		top = append(top, MenuItem{
			IsGroup:      true,
			Label:        label,
			Children:     children,
			MenuPosition: minPos,
		})
	}

	sort.Slice(top, func(i, j int) bool {
		return top[i].MenuPosition < top[j].MenuPosition
	})
	return top
}

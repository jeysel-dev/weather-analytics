package labels

// Traduções canônicas de enum para PT-BR no backend (spec 014).
// Devem manter paridade exata chave -> valor com web/src/labels.ts.

var AlertTypePT = map[string]string{
	"cold_anomaly":   "Anomalia de Frio",
	"precip_anomaly": "Anomalia de Precipitação",
	"heat_anomaly":   "Anomalia de Calor",
	"heavy_rain":     "Chuva Forte",
}

var SeverityPT = map[string]string{
	"critical": "Crítica",
	"high":     "Alta",
	"medium":   "Média",
	"low":      "Baixa",
}

var ClassLabelsPT = map[string]string{
	"dry":      "Seco",
	"light":    "Leve",
	"moderate": "Moderado",
	"heavy":    "Forte",
	"extreme":  "Extremo",
}

// TranslateAlertType traduz o código de alerta ou retorna o valor cru como fallback.
func TranslateAlertType(code string) string {
	if v, ok := AlertTypePT[code]; ok {
		return v
	}
	return code
}

// TranslateSeverity traduz o código de severidade ou retorna o valor cru como fallback.
func TranslateSeverity(code string) string {
	if v, ok := SeverityPT[code]; ok {
		return v
	}
	return code
}

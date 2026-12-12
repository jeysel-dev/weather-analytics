package web

import (
	"encoding/json"
	"fmt"
	"io/fs"
)

// Assets contém os caminhos resolvidos com hash do entrypoint Vite src/main.ts.
type Assets struct {
	MainJS  string
	MainCSS []string
}

type manifestEntry struct {
	File string   `json:"file"`
	CSS  []string `json:"css"`
}

// LoadMainEntry lê `.vite/manifest.json` a partir de staticFS (fail-fast — spec 006).
func LoadMainEntry(staticFS fs.FS) (Assets, error) {
	const manifestRel = ".vite/manifest.json"
	data, err := fs.ReadFile(staticFS, manifestRel)
	if err != nil {
		return Assets{}, fmt.Errorf(
			"manifest do Vite não encontrado em %s — rode `npm run build` em web/ antes de iniciar a API (spec 006): %w",
			manifestRel,
			err,
		)
	}

	var manifest map[string]manifestEntry
	if err := json.Unmarshal(data, &manifest); err != nil {
		return Assets{}, fmt.Errorf("manifest do Vite inválido (%s): %w", manifestRel, err)
	}

	entry, ok := manifest["src/main.ts"]
	if !ok || entry.File == "" {
		return Assets{}, fmt.Errorf("manifest do Vite (%s) não tem entrada válida para src/main.ts (spec 006)", manifestRel)
	}

	cssList := make([]string, 0, len(entry.CSS))
	for _, css := range entry.CSS {
		cssList = append(cssList, "/static/api/"+css)
	}
	return Assets{
		MainJS:  "/static/api/" + entry.File,
		MainCSS: cssList,
	}, nil
}

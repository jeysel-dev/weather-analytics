package web

import (
	"bytes"
	"context"
	"embed"
	"encoding/json"
	"fmt"
	"html/template"
	"io/fs"
	"log/slog"
	"net/http"
	"os"
	"strings"

	"github.com/go-chi/chi/v5"
)

//go:embed templates/*.html
var embeddedTemplates embed.FS

//go:embed all:static
var embeddedStatic embed.FS

// DefaultStaticFS devolve o fs.FS dos assets estáticos: usa staticDir quando
// informado; caso contrário usa o embed.FS compilado no binário.
func DefaultStaticFS(staticDir string) (fs.FS, error) {
	if staticDir != "" {
		return os.DirFS(staticDir), nil
	}
	sub, err := fs.Sub(embeddedStatic, "static")
	if err != nil {
		return nil, err
	}
	return sub, nil
}

// Renderer encapsula os templates pré-compilados, assets do Vite e o menu central.
type Renderer struct {
	templates map[string]*template.Template
	assets    Assets
	menu      []MenuItem
	staticFS  fs.FS
}

type templateData struct {
	Page    string
	MainJS  string
	MainCSS []string
	Menu    []MenuItem
}

// NewRenderer carrega o manifest do Vite (fail-fast) e compila todos os templates SSR.
func NewRenderer(staticFS fs.FS) (*Renderer, error) {
	assets, err := LoadMainEntry(staticFS)
	if err != nil {
		return nil, err
	}

	funcMap := template.FuncMap{
		"icon": Icon,
	}

	tmpls := make(map[string]*template.Template, len(Pages))
	for _, p := range Pages {
		t, err := template.New("layout.html").Funcs(funcMap).ParseFS(
			embeddedTemplates,
			"templates/layout.html",
			"templates/_share_button.html",
			"templates/"+p.Template,
		)
		if err != nil {
			return nil, fmt.Errorf("erro compilando template %s: %w", p.Template, err)
		}
		tmpls[p.Template] = t
	}

	return &Renderer{
		templates: tmpls,
		assets:    assets,
		menu:      BuildMenu(Pages),
		staticFS:  staticFS,
	}, nil
}

// RegisterRoutes registra páginas SSR, redirects 308, arquivos estáticos e /health no chi.Router.
func (r *Renderer) RegisterRoutes(router chi.Router) {
	// Liveness probe (nunca depende do BigQuery).
	router.Get("/health", func(w http.ResponseWriter, req *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_ = json.NewEncoder(w).Encode(map[string]string{"status": "ok"})
	})

	// Páginas SSR a partir da estrutura central Pages.
	for _, page := range Pages {
		p := page
		router.Get(p.Path, func(w http.ResponseWriter, req *http.Request) {
			r.renderPage(w, p.Template, p.PageID)
		})
	}

	// Redirects 308 (Streamlit legado + relatórios consolidados), preservando query string.
	registerRedirect := func(oldPath, newPath string) {
		router.Get(oldPath, func(w http.ResponseWriter, req *http.Request) {
			loc := newPath
			if req.URL.RawQuery != "" {
				loc = newPath + "?" + req.URL.RawQuery
			}
			http.Redirect(w, req, loc, http.StatusPermanentRedirect)
		})
	}
	for oldPath, newPath := range LegacyStreamlitRedirects {
		registerRedirect(oldPath, newPath)
	}
	for oldPath, newPath := range ConsolidatedReportRedirects {
		registerRedirect(oldPath, newPath)
	}

	// Assets estáticos servidos sob /static/api/ com Cache-Control: immutable para assets com hash.
	fileServer := http.StripPrefix("/static/api/", http.FileServer(http.FS(r.staticFS)))
	router.Get("/static/api/*", func(w http.ResponseWriter, req *http.Request) {
		if strings.HasPrefix(req.URL.Path, "/static/api/assets/") {
			w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
		}
		fileServer.ServeHTTP(w, req)
	})
}

// RegisterReadyRoute registra GET /ready fora do OpenAPI (spec 032).
// Detalhes internos de erro ficam apenas no log; a resposta 503 é genérica.
func RegisterReadyRoute(router chi.Router, check func(ctx context.Context) error) {
	router.Get("/ready", func(w http.ResponseWriter, req *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if check == nil {
			w.WriteHeader(http.StatusServiceUnavailable)
			_ = json.NewEncoder(w).Encode(map[string]string{"status": "unavailable"})
			return
		}
		if err := check(req.Context()); err != nil {
			slog.Warn("BigQuery readiness check falhou", "error", err)
			w.WriteHeader(http.StatusServiceUnavailable)
			_ = json.NewEncoder(w).Encode(map[string]string{"status": "unavailable"})
			return
		}
		w.WriteHeader(http.StatusOK)
		_ = json.NewEncoder(w).Encode(map[string]string{"status": "ok"})
	})
}

func (r *Renderer) renderPage(w http.ResponseWriter, tmplName, pageID string) {
	t, ok := r.templates[tmplName]
	if !ok {
		http.Error(w, "template não encontrado", http.StatusInternalServerError)
		return
	}
	var buf bytes.Buffer
	err := t.ExecuteTemplate(&buf, "layout.html", templateData{
		Page:    pageID,
		MainJS:  r.assets.MainJS,
		MainCSS: r.assets.MainCSS,
		Menu:    r.menu,
	})
	if err != nil {
		http.Error(w, "erro renderizando página", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(buf.Bytes())
}

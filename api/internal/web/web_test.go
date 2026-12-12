package web

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/go-chi/chi/v5"
)

func testStaticFS() fstest.MapFS {
	return fstest.MapFS{
		".vite/manifest.json": &fstest.MapFile{
			Data: []byte(`{"src/main.ts":{"file":"assets/main-abc123.js","css":["assets/main-abc123.css"]}}`),
		},
		"assets/main-abc123.js": &fstest.MapFile{
			Data: []byte(`console.log("ok");`),
		},
		"assets/main-abc123.css": &fstest.MapFile{
			Data: []byte(`body{}`),
		},
		"sc-municipios.geojson": &fstest.MapFile{
			Data: []byte(`{"type":"FeatureCollection","features":[]}`),
		},
	}
}

func newTestRouter(t *testing.T) http.Handler {
	t.Helper()
	r := chi.NewRouter()
	renderer, err := NewRenderer(testStaticFS())
	if err != nil {
		t.Fatalf("NewRenderer falhou: %v", err)
	}
	renderer.RegisterRoutes(r)
	return r
}

func TestHealthReturnsOK(t *testing.T) {
	h := newTestRouter(t)
	req := httptest.NewRequest(http.MethodGet, "/health", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("esperado 200, obtido %d", rec.Code)
	}
	var body map[string]string
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("JSON inválido: %v", err)
	}
	if body["status"] != "ok" {
		t.Fatalf("esperado status=ok, obtido %#v", body)
	}
}

func TestManifestFailFastWhenMissing(t *testing.T) {
	if _, err := NewRenderer(fstest.MapFS{}); err == nil {
		t.Fatal("esperado erro fail-fast quando .vite/manifest.json está ausente")
	}
}

func TestAllPageRoutesRender(t *testing.T) {
	h := newTestRouter(t)
	for _, p := range Pages {
		t.Run(p.PageID, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, p.Path, nil)
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, req)

			if rec.Code != http.StatusOK {
				t.Fatalf("rota %s retornou %d", p.Path, rec.Code)
			}
			ct := rec.Header().Get("Content-Type")
			if !strings.Contains(ct, "text/html") {
				t.Fatalf("esperado text/html, obtido %s", ct)
			}
			body := rec.Body.String()
			if !strings.Contains(body, `class="site-nav"`) {
				t.Fatalf("rota %s sem navbar", p.Path)
			}
			if !strings.Contains(body, `data-page="`+p.PageID+`"`) {
				t.Fatalf("rota %s sem data-page=%s", p.Path, p.PageID)
			}
			if !strings.Contains(body, `/static/api/assets/main-abc123.js`) {
				t.Fatalf("rota %s sem script main_js do manifest", p.Path)
			}
		})
	}
}

func TestRelatoriosSubmenuListsAllReportPages(t *testing.T) {
	menu := BuildMenu(Pages)
	var group *MenuItem
	for i := range menu {
		if menu[i].IsGroup && menu[i].Label == "Relatórios" {
			group = &menu[i]
			break
		}
	}
	if group == nil {
		t.Fatal("submenu Relatórios não encontrado")
	}
	got := make(map[string]bool)
	for _, c := range group.Children {
		got[c.PageID] = true
	}
	want := make(map[string]bool)
	for _, p := range Pages {
		if p.MenuGroup == "Relatórios" {
			want[p.PageID] = true
		}
	}
	if len(got) != len(want) {
		t.Fatalf("divergência no submenu Relatórios: got=%v want=%v", got, want)
	}
	for k := range want {
		if !got[k] {
			t.Fatalf("página %s ausente no submenu Relatórios", k)
		}
	}
}

func TestLegacyAndConsolidatedRedirects308(t *testing.T) {
	h := newTestRouter(t)

	expectedLegacy := map[string]string{
		"/Temperatura":          "/temperatura",
		"/Precipitacao":         "/precipitacao",
		"/Alertas":              "/alertas",
		"/Cidades":              "/cidades",
		"/Comparativo":          "/comparativo",
		"/Relatorio_por_Cidade": "/relatorio-cidade",
		"/Horario":              "/horario",
	}

	for oldPath, newPath := range expectedLegacy {
		req := httptest.NewRequest(http.MethodGet, oldPath, nil)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusPermanentRedirect {
			t.Fatalf("%s: esperado 308, obtido %d", oldPath, rec.Code)
		}
		if got := rec.Header().Get("Location"); got != newPath {
			t.Fatalf("%s: esperado Location=%s, obtido %s", oldPath, newPath, got)
		}
	}

	// Preserva query string
	req := httptest.NewRequest(http.MethodGet, "/Relatorio_por_Cidade?cidades=Florianopolis&inicio=2026-01-01", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusPermanentRedirect {
		t.Fatalf("esperado 308, obtido %d", rec.Code)
	}
	wantLoc := "/relatorio-cidade?cidades=Florianopolis&inicio=2026-01-01"
	if got := rec.Header().Get("Location"); got != wantLoc {
		t.Fatalf("esperado Location=%s, obtido %s", wantLoc, got)
	}

	for oldPath, newPath := range ConsolidatedReportRedirects {
		req := httptest.NewRequest(http.MethodGet, oldPath, nil)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusPermanentRedirect {
			t.Fatalf("%s: esperado 308, obtido %d", oldPath, rec.Code)
		}
		if got := rec.Header().Get("Location"); got != newPath {
			t.Fatalf("%s: esperado Location=%s, obtido %s", oldPath, newPath, got)
		}
	}
}

func TestStaticAssetsCacheControlImmutable(t *testing.T) {
	h := newTestRouter(t)

	req := httptest.NewRequest(http.MethodGet, "/static/api/assets/main-abc123.js", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("esperado 200, obtido %d", rec.Code)
	}
	cc := rec.Header().Get("Cache-Control")
	if !strings.Contains(cc, "immutable") {
		t.Fatalf("esperado Cache-Control immutable em asset com hash, obtido %q", cc)
	}
}

func TestReadyEndpointSuccessAndSanitizedError(t *testing.T) {
	rOK := chi.NewRouter()
	RegisterReadyRoute(rOK, func(ctx context.Context) error { return nil })
	recOK := httptest.NewRecorder()
	rOK.ServeHTTP(recOK, httptest.NewRequest(http.MethodGet, "/ready", nil))
	if recOK.Code != http.StatusOK || !strings.Contains(recOK.Body.String(), `"ok"`) {
		t.Fatalf("esperado 200 ok, obtido %d %s", recOK.Code, recOK.Body.String())
	}

	rFail := chi.NewRouter()
	RegisterReadyRoute(rFail, func(ctx context.Context) error {
		return errors.New("project=my-secret-proj key=/app/secrets/sa.json")
	})
	recFail := httptest.NewRecorder()
	rFail.ServeHTTP(recFail, httptest.NewRequest(http.MethodGet, "/ready", nil))
	if recFail.Code != http.StatusServiceUnavailable {
		t.Fatalf("esperado 503, obtido %d", recFail.Code)
	}
	body := recFail.Body.String()
	if strings.Contains(body, "my-secret-proj") || strings.Contains(body, "/app/secrets") {
		t.Fatalf("resposta 503 vazou detalhes internos: %s", body)
	}
}

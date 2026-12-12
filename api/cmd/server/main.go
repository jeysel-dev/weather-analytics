package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/danielgtaylor/huma/v2/adapters/humachi"
	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"

	"github.com/jeysel-dev/weather-analytics/api/internal/bq"
	"github.com/jeysel-dev/weather-analytics/api/internal/config"
	"github.com/jeysel-dev/weather-analytics/api/internal/handlers"
	"github.com/jeysel-dev/weather-analytics/api/internal/web"
)

func main() {
	healthcheck := flag.Bool("healthcheck", false, "Executa verificação HTTP em /health e encerra com código 0 ou 1")
	flag.Parse()

	cfg := config.FromEnv()

	if *healthcheck {
		os.Exit(runHealthcheck(cfg.Port))
	}

	staticFS, err := web.DefaultStaticFS(cfg.StaticDir)
	if err != nil {
		slog.Error("Erro carregando sistema de arquivos estático", "error", err)
		os.Exit(1)
	}

	// Fail-fast: valida manifest do Vite e compila todos os templates antes de subir.
	renderer, err := web.NewRenderer(staticFS)
	if err != nil {
		slog.Error("Falha na inicialização SSR", "error", err)
		os.Exit(1)
	}

	bqClient := bq.NewClient(cfg)
	defer func() {
		if err := bqClient.Close(); err != nil {
			slog.Warn("Erro fechando cliente BigQuery", "error", err)
		}
	}()

	router := chi.NewRouter()
	router.Use(middleware.RealIP)
	router.Use(middleware.Recoverer)

	renderer.RegisterRoutes(router)
	web.RegisterReadyRoute(router, bqClient.Ready)

	humaCfg := huma.DefaultConfig("Weather Analytics — API", "1.0.0")
	humaCfg.Info.Description = "Camada de serving do dashboard: páginas SSR (html/template) + endpoints JSON (/api/v1/*)."
	api := humachi.New(router, humaCfg)

	svc := handlers.NewService(bqClient)
	svc.RegisterAll(api)

	srv := &http.Server{
		Addr:              ":" + cfg.Port,
		Handler:           router,
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      60 * time.Second,
		IdleTimeout:       120 * time.Second,
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	go func() {
		slog.Info("Weather Analytics API (Go) iniciada", "port", cfg.Port)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			slog.Error("Erro no servidor HTTP", "error", err)
			os.Exit(1)
		}
	}()

	<-ctx.Done()
	slog.Info("Encerrando servidor...")
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		slog.Error("Erro no graceful shutdown", "error", err)
		os.Exit(1)
	}
}

func runHealthcheck(port string) int {
	client := &http.Client{Timeout: 5 * time.Second}
	url := fmt.Sprintf("http://127.0.0.1:%s/health", port)
	resp, err := client.Get(url)
	if err != nil {
		fmt.Fprintf(os.Stderr, "healthcheck falhou: %v\n", err)
		return 1
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		fmt.Fprintf(os.Stderr, "healthcheck retornou HTTP %d\n", resp.StatusCode)
		return 1
	}
	return 0
}

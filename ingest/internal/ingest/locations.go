package ingest

import (
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// Location representa um município de Santa Catarina lido de locations.csv.
type Location struct {
	ID  string
	Lat float64
	Lon float64
}

// LoadLocations carrega os municípios a partir do primeiro caminho existente:
// LOCATIONS_CSV, /app/dbt/seeds/locations.csv, ../dbt/seeds/locations.csv ou dbt/seeds/locations.csv.
func LoadLocations(explicitPath string) ([]Location, string, error) {
	candidates := []string{
		explicitPath,
		"/app/dbt/seeds/locations.csv",
		filepath.Join("..", "dbt", "seeds", "locations.csv"),
		filepath.Join("dbt", "seeds", "locations.csv"),
	}

	for _, path := range candidates {
		if path == "" {
			continue
		}
		info, err := os.Stat(path)
		if err != nil || info.IsDir() {
			continue
		}
		locs, err := readLocationsCSV(path)
		if err != nil {
			return nil, "", fmt.Errorf("erro lendo %s: %w", path, err)
		}
		slog.Info("Municípios carregados", "count", len(locs), "path", path)
		return locs, path, nil
	}

	return nil, "", errors.New("locations.csv não encontrado. Defina LOCATIONS_CSV ou rode dentro do container")
}

func readLocationsCSV(path string) ([]Location, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()

	reader := csv.NewReader(f)
	header, err := reader.Read()
	if err != nil {
		return nil, fmt.Errorf("cabeçalho CSV inválido: %w", err)
	}

	idxID, idxLat, idxLon := -1, -1, -1
	for i, col := range header {
		switch strings.TrimSpace(strings.TrimPrefix(col, "\ufeff")) {
		case "location_id":
			idxID = i
		case "latitude":
			idxLat = i
		case "longitude":
			idxLon = i
		}
	}
	if idxID < 0 || idxLat < 0 || idxLon < 0 {
		return nil, fmt.Errorf("colunas obrigatórias ausentes no CSV (esperado location_id, latitude, longitude)")
	}

	var locations []Location
	lineNum := 1
	for {
		row, err := reader.Read()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("linha %d: %w", lineNum+1, err)
		}
		lineNum++

		lat, err := strconv.ParseFloat(strings.TrimSpace(row[idxLat]), 64)
		if err != nil {
			return nil, fmt.Errorf("linha %d latitude inválida: %w", lineNum, err)
		}
		lon, err := strconv.ParseFloat(strings.TrimSpace(row[idxLon]), 64)
		if err != nil {
			return nil, fmt.Errorf("linha %d longitude inválida: %w", lineNum, err)
		}
		locations = append(locations, Location{
			ID:  strings.TrimSpace(row[idxID]),
			Lat: lat,
			Lon: lon,
		})
	}
	return locations, nil
}

// ChunkLocations divide a lista de localidades em lotes de tamanho batchSize (mínimo 1).
func ChunkLocations(locations []Location, batchSize int) [][]Location {
	if len(locations) == 0 {
		return nil
	}
	size := batchSize
	if size < 1 {
		size = 1
	}
	chunks := make([][]Location, 0, (len(locations)+size-1)/size)
	for i := 0; i < len(locations); i += size {
		end := i + size
		if end > len(locations) {
			end = len(locations)
		}
		chunks = append(chunks, locations[i:end])
	}
	return chunks
}

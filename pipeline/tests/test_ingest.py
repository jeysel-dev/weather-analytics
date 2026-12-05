"""Testes unitários da lógica de ingestão (pipeline/ingest.py)."""

from unittest.mock import MagicMock, patch

import pytest

import ingest


def test_chunk_locations_splits_evenly_and_remainder():
    locs = [{"id": f"c{i}", "lat": -27.0, "lon": -49.0} for i in range(5)]
    chunks = list(ingest.chunk_locations(locs, batch_size=2))
    assert [len(c) for c in chunks] == [2, 2, 1]


def test_norm_ts_adds_seconds_and_replaces_t():
    assert ingest._norm_ts("2026-09-01T14:30") == "2026-09-01 14:30:00"
    assert ingest._norm_ts("2026-09-01T14:30:15") == "2026-09-01 14:30:15"
    assert ingest._norm_ts(None) is None


def test_fetch_forecast_batch_normalizes_single_dict_response():
    session = MagicMock()
    resp = MagicMock()
    resp.json.return_value = {"latitude": -27.6, "daily": {"time": ["2026-09-01"]}}
    session.get.return_value = resp

    batch = [{"id": "florianopolis", "lat": -27.6, "lon": -48.5}]
    result = ingest.fetch_forecast_batch(session, batch, "2026-09-01", "2026-09-01")
    assert len(result) == 1
    assert result[0]["latitude"] == -27.6


def test_fetch_forecast_batch_raises_on_length_mismatch():
    session = MagicMock()
    resp = MagicMock()
    resp.json.return_value = [{"latitude": -27.6}]
    session.get.return_value = resp

    batch = [
        {"id": "florianopolis", "lat": -27.6, "lon": -48.5},
        {"id": "joinville", "lat": -26.3, "lon": -48.8},
    ]
    with pytest.raises(ValueError, match="retornou 1 itens para lote de 2"):
        ingest.fetch_forecast_batch(session, batch, "2026-09-01", "2026-09-01")


def test_iter_daily_and_hourly_flatten_records():
    raw = {
        "latitude": -27.6,
        "longitude": -48.5,
        "elevation": 10.0,
        "timezone": "America/Sao_Paulo",
        "daily": {
            "time": ["2026-09-01"],
            "temperature_2m_max": [28.5],
            "temperature_2m_min": [16.2],
            "precipitation_sum": [12.4],
            "rain_sum": [12.4],
            "wind_speed_10m_max": [34.0],
            "sunrise": ["2026-09-01T06:25"],
            "sunset": ["2026-09-01T18:05"],
            "uv_index_max": [7.5],
        },
        "hourly": {
            "time": ["2026-09-01T00:00"],
            "temperature_2m": [18.0],
            "relative_humidity_2m": [82],
            "precipitation": [0.0],
            "wind_speed_10m": [10.5],
            "wind_direction_10m": [180],
            "surface_pressure": [1015.2],
            "cloud_cover": [40],
            "visibility": [10000.0],
            "weather_code": [2],
        },
    }
    daily = list(ingest.iter_daily(raw, "florianopolis", "2026-09-02T00:00:00+00:00"))
    hourly = list(ingest.iter_hourly(raw, "florianopolis", "2026-09-02T00:00:00+00:00"))

    assert len(daily) == 1
    assert daily[0]["sunrise"] == "2026-09-01 06:25:00"
    assert daily[0]["location_id"] == "florianopolis"

    assert len(hourly) == 1
    assert hourly[0]["timestamp"] == "2026-09-01 00:00:00"
    assert hourly[0]["weather_code"] == 2


def test_run_aborts_before_deleting_bigquery_when_fetch_fails():
    locs = [{"id": "florianopolis", "lat": -27.6, "lon": -48.5}]
    with (
        patch.object(ingest, "GCP_PROJECT", "test-project"),
        patch.object(ingest, "load_locations", return_value=locs),
        patch.object(ingest, "fetch_forecast_batch", side_effect=RuntimeError("API down")),
        patch.object(ingest, "get_bq_client") as mock_bq,
        patch.object(ingest, "delete_window") as mock_del,
        patch.object(ingest, "insert_rows") as mock_ins,
    ):
        with pytest.raises(SystemExit) as exc:
            ingest.run("2026-09-01", "2026-09-02")
        assert exc.value.code == 1
        mock_bq.assert_not_called()
        mock_del.assert_not_called()
        mock_ins.assert_not_called()

#!/usr/bin/env python3
"""
ingest.py
---------
Coleta dados da API Open-Meteo para os 295 municípios de SC em lotes
(multi-location batching) e grava diretamente no BigQuery (dataset: weather_raw).

Uso:
  python ingest.py                                    # últimos 2 dias (padrão)
  python ingest.py --days 7                           # últimos 7 dias
  python ingest.py --start 2024-01-01 --end 2024-12-31  # backfill
"""

import argparse
import csv
import logging
import os
import sys
from datetime import date, datetime, timedelta, timezone
from typing import Generator

import requests
from google.cloud import bigquery
from google.oauth2 import service_account
from requests.adapters import HTTPAdapter
from urllib3.util.retry import Retry

logging.basicConfig(
    level=logging.INFO,
    format="%(asctime)s [%(levelname)s] %(message)s",
    datefmt="%Y-%m-%d %H:%M:%S",
)
log = logging.getLogger(__name__)

# ── Configuração ─────────────────────────────────────────────────────────────

API_BASE = "https://api.open-meteo.com/v1"
API_TIMEOUT = 30
BATCH_SIZE = int(os.environ.get("OPEN_METEO_BATCH_SIZE", "50"))
MAX_FAILURE_RATE = float(os.environ.get("INGEST_MAX_FAILURE_RATE", "0.10"))

GCP_PROJECT = os.environ.get("GCP_PROJECT_ID", "")
BQ_DATASET = os.environ.get("BIGQUERY_RAW_DATASET", "weather_raw")
BQ_LOCATION = os.environ.get("BIGQUERY_LOCATION", "southamerica-east1")

HOURLY_VARS = (
    "temperature_2m,relative_humidity_2m,precipitation,"
    "wind_speed_10m,wind_direction_10m,surface_pressure,"
    "cloud_cover,visibility,weather_code"
)

DAILY_VARS = (
    "temperature_2m_max,temperature_2m_min,precipitation_sum,"
    "rain_sum,wind_speed_10m_max,sunrise,sunset,uv_index_max"
)

# ── Schema BigQuery ──────────────────────────────────────────────────────────

BQ_SCHEMA = {
    "open_meteo_daily": [
        bigquery.SchemaField("location_id", "STRING", mode="REQUIRED"),
        bigquery.SchemaField("date", "DATE", mode="REQUIRED"),
        bigquery.SchemaField("latitude", "FLOAT64"),
        bigquery.SchemaField("longitude", "FLOAT64"),
        bigquery.SchemaField("temperature_2m_max", "FLOAT64"),
        bigquery.SchemaField("temperature_2m_min", "FLOAT64"),
        bigquery.SchemaField("precipitation_sum", "FLOAT64"),
        bigquery.SchemaField("rain_sum", "FLOAT64"),
        bigquery.SchemaField("wind_speed_10m_max", "FLOAT64"),
        bigquery.SchemaField("sunrise", "TIMESTAMP"),
        bigquery.SchemaField("sunset", "TIMESTAMP"),
        bigquery.SchemaField("uv_index_max", "FLOAT64"),
        bigquery.SchemaField("_extracted_at", "TIMESTAMP"),
    ],
    "open_meteo_hourly": [
        bigquery.SchemaField("location_id", "STRING", mode="REQUIRED"),
        bigquery.SchemaField("timestamp", "TIMESTAMP", mode="REQUIRED"),
        bigquery.SchemaField("latitude", "FLOAT64"),
        bigquery.SchemaField("longitude", "FLOAT64"),
        bigquery.SchemaField("elevation", "FLOAT64"),
        bigquery.SchemaField("timezone", "STRING"),
        bigquery.SchemaField("temperature_2m", "FLOAT64"),
        bigquery.SchemaField("relative_humidity_2m", "INT64"),
        bigquery.SchemaField("precipitation", "FLOAT64"),
        bigquery.SchemaField("wind_speed_10m", "FLOAT64"),
        bigquery.SchemaField("wind_direction_10m", "INT64"),
        bigquery.SchemaField("surface_pressure", "FLOAT64"),
        bigquery.SchemaField("cloud_cover", "INT64"),
        bigquery.SchemaField("visibility", "FLOAT64"),
        bigquery.SchemaField("weather_code", "INT64"),
        bigquery.SchemaField("_extracted_at", "TIMESTAMP"),
    ],
}

# ── Localidades ──────────────────────────────────────────────────────────────


def load_locations() -> list[dict]:
    candidates = [
        os.environ.get("LOCATIONS_CSV", ""),
        "/app/dbt/seeds/locations.csv",
        os.path.join(os.path.dirname(__file__), "../dbt/seeds/locations.csv"),
    ]
    for path in candidates:
        if path and os.path.exists(path):
            locations = []
            with open(path, newline="", encoding="utf-8") as f:
                for row in csv.DictReader(f):
                    locations.append({
                        "id": row["location_id"],
                        "lat": float(row["latitude"]),
                        "lon": float(row["longitude"]),
                    })
            log.info(f"Carregados {len(locations)} municípios de {path}")
            return locations
    raise FileNotFoundError(
        "locations.csv não encontrado. Defina LOCATIONS_CSV ou rode dentro do container."
    )


def chunk_locations(locations: list[dict], batch_size: int = BATCH_SIZE) -> Generator[list[dict], None, None]:
    """Divide a lista de localidades em lotes de tamanho `batch_size`."""
    size = max(1, batch_size)
    for i in range(0, len(locations), size):
        yield locations[i : i + size]


# ── Open-Meteo API ───────────────────────────────────────────────────────────


def build_session() -> requests.Session:
    """Cria sessão HTTP com keep-alive e retry exponencial para falhas transitórias."""
    session = requests.Session()
    retry = Retry(
        total=3,
        connect=3,
        read=3,
        status=3,
        backoff_factor=1.5,
        status_forcelist=(429, 500, 502, 503, 504),
        allowed_methods=("GET",),
        respect_retry_after_header=True,
    )
    adapter = HTTPAdapter(max_retries=retry)
    session.mount("https://", adapter)
    session.mount("http://", adapter)
    return session


def fetch_forecast_batch(
    session: requests.Session,
    batch: list[dict],
    start_date: str,
    end_date: str,
) -> list[dict]:
    """Busca previsão/histórico recente para um lote de municípios em uma única chamada.

    A Open-Meteo devolve `dict` quando há 1 coordenada e `list[dict]` quando há 2+.
    Esta função normaliza ambos os casos para `list[dict]` na mesma ordem de `batch`.
    """
    resp = session.get(
        f"{API_BASE}/forecast",
        params={
            "latitude": ",".join(str(loc["lat"]) for loc in batch),
            "longitude": ",".join(str(loc["lon"]) for loc in batch),
            "hourly": HOURLY_VARS,
            "daily": DAILY_VARS,
            "timezone": "America/Sao_Paulo",
            "start_date": start_date,
            "end_date": end_date,
        },
        timeout=API_TIMEOUT,
    )
    resp.raise_for_status()
    payload = resp.json()
    items = payload if isinstance(payload, list) else [payload]
    if len(items) != len(batch):
        raise ValueError(
            f"Resposta Open-Meteo retornou {len(items)} itens para lote de {len(batch)} municípios"
        )
    return items


# ── Flatten ──────────────────────────────────────────────────────────────────


def _norm_ts(s) -> str | None:
    """Normaliza string de datetime para formato TIMESTAMP aceito pelo BigQuery."""
    if s is None:
        return None
    s = str(s)
    if len(s) == 16:  # "YYYY-MM-DDTHH:MM" → adiciona segundos
        s = s + ":00"
    return s.replace("T", " ")


def iter_hourly(raw: dict, location_id: str, extracted_at: str) -> Generator[dict, None, None]:
    hourly = raw.get("hourly", {})
    times = hourly.get("time", [])
    n = len(times)
    temp = hourly.get("temperature_2m", [None] * n)
    hum = hourly.get("relative_humidity_2m", [None] * n)
    precip = hourly.get("precipitation", [None] * n)
    wind_spd = hourly.get("wind_speed_10m", [None] * n)
    wind_dir = hourly.get("wind_direction_10m", [None] * n)
    pressure = hourly.get("surface_pressure", [None] * n)
    clouds = hourly.get("cloud_cover", [None] * n)
    vis = hourly.get("visibility", [None] * n)
    wcode = hourly.get("weather_code", [None] * n)

    for i, ts in enumerate(times):
        yield {
            "location_id": location_id,
            "timestamp": _norm_ts(ts),
            "latitude": raw.get("latitude"),
            "longitude": raw.get("longitude"),
            "elevation": raw.get("elevation"),
            "timezone": raw.get("timezone"),
            "temperature_2m": temp[i],
            "relative_humidity_2m": hum[i],
            "precipitation": precip[i],
            "wind_speed_10m": wind_spd[i],
            "wind_direction_10m": wind_dir[i],
            "surface_pressure": pressure[i],
            "cloud_cover": clouds[i],
            "visibility": vis[i],
            "weather_code": wcode[i],
            "_extracted_at": extracted_at,
        }


def iter_daily(raw: dict, location_id: str, extracted_at: str) -> Generator[dict, None, None]:
    daily = raw.get("daily", {})
    dates = daily.get("time", [])
    n = len(dates)
    t_max = daily.get("temperature_2m_max", [None] * n)
    t_min = daily.get("temperature_2m_min", [None] * n)
    precip = daily.get("precipitation_sum", [None] * n)
    rain = daily.get("rain_sum", [None] * n)
    wind = daily.get("wind_speed_10m_max", [None] * n)
    sunrise = daily.get("sunrise", [None] * n)
    sunset = daily.get("sunset", [None] * n)
    uv = daily.get("uv_index_max", [None] * n)

    for i, d in enumerate(dates):
        yield {
            "location_id": location_id,
            "date": d,
            "latitude": raw.get("latitude"),
            "longitude": raw.get("longitude"),
            "temperature_2m_max": t_max[i],
            "temperature_2m_min": t_min[i],
            "precipitation_sum": precip[i],
            "rain_sum": rain[i],
            "wind_speed_10m_max": wind[i],
            "sunrise": _norm_ts(sunrise[i]),
            "sunset": _norm_ts(sunset[i]),
            "uv_index_max": uv[i],
            "_extracted_at": extracted_at,
        }


# ── BigQuery ─────────────────────────────────────────────────────────────────


def get_bq_client() -> bigquery.Client:
    key_path = os.environ.get("GOOGLE_APPLICATION_CREDENTIALS_PIPELINE")
    if not key_path:
        raise EnvironmentError(
            "GOOGLE_APPLICATION_CREDENTIALS_PIPELINE não definido. Aponte "
            "para o JSON da service account do pipeline/dbt."
        )
    credentials = service_account.Credentials.from_service_account_file(key_path)
    return bigquery.Client(project=GCP_PROJECT, credentials=credentials)


def ensure_dataset(client: bigquery.Client) -> None:
    dataset_ref = bigquery.Dataset(f"{GCP_PROJECT}.{BQ_DATASET}")
    dataset_ref.location = BQ_LOCATION
    client.create_dataset(dataset_ref, exists_ok=True)


def ensure_table(client: bigquery.Client, table_name: str) -> None:
    table_id = f"{GCP_PROJECT}.{BQ_DATASET}.{table_name}"
    table = bigquery.Table(table_id, schema=BQ_SCHEMA[table_name])
    table.clustering_fields = ["location_id"]
    if table_name == "open_meteo_daily":
        # Sem expiração: mantém histórico suficiente para a janela móvel de 30d
        # em int_weather__daily_enriched e eventuais reprocessamentos.
        table.time_partitioning = bigquery.TimePartitioning(
            type_=bigquery.TimePartitioningType.DAY,
            field="date",
        )
    else:
        # open_meteo_hourly expira em ~450 dias; o histórico completo vive em
        # mart_climate__hourly_facts (materialized='incremental').
        table.time_partitioning = bigquery.TimePartitioning(
            type_=bigquery.TimePartitioningType.DAY,
            field="timestamp",
            expiration_ms=450 * 24 * 60 * 60 * 1000,
        )
    client.create_table(table, exists_ok=True)


def delete_window(client: bigquery.Client, table_name: str, start_date: str, end_date: str) -> None:
    """Remove registros apenas do intervalo [start_date, end_date] que será re-carregado."""
    table_id = f"{GCP_PROJECT}.{BQ_DATASET}.{table_name}"
    if table_name == "open_meteo_daily":
        dml = f"DELETE FROM `{table_id}` WHERE `date` BETWEEN @start_date AND @end_date"
        params = [
            bigquery.ScalarQueryParameter("start_date", "DATE", start_date),
            bigquery.ScalarQueryParameter("end_date", "DATE", end_date),
        ]
    else:
        dml = (
            f"DELETE FROM `{table_id}` "
            "WHERE `timestamp` >= TIMESTAMP(@start_ts) AND `timestamp` <= TIMESTAMP(@end_ts)"
        )
        params = [
            bigquery.ScalarQueryParameter("start_ts", "STRING", f"{start_date} 00:00:00"),
            bigquery.ScalarQueryParameter("end_ts", "STRING", f"{end_date} 23:59:59"),
        ]
    job_config = bigquery.QueryJobConfig(query_parameters=params)
    client.query(dml, job_config=job_config).result()
    log.info(f"Deletados registros de {table_name} no intervalo {start_date} → {end_date}")


def insert_rows(client: bigquery.Client, table_name: str, records: list[dict]) -> None:
    if not records:
        log.warning(f"Nenhum registro para inserir em {table_name}")
        return
    table_id = f"{GCP_PROJECT}.{BQ_DATASET}.{table_name}"
    job_config = bigquery.LoadJobConfig(
        schema=BQ_SCHEMA[table_name],
        write_disposition=bigquery.WriteDisposition.WRITE_APPEND,
        source_format=bigquery.SourceFormat.NEWLINE_DELIMITED_JSON,
    )
    job = client.load_table_from_json(records, table_id, job_config=job_config)
    job.result()
    log.info(f"Inseridos {len(records)} registros em {table_name}")


# ── Coleta principal ─────────────────────────────────────────────────────────


def run(start_date: str, end_date: str) -> None:
    if not GCP_PROJECT:
        log.error("GCP_PROJECT_ID não definido")
        sys.exit(1)

    locations = load_locations()
    extracted_at = datetime.now(timezone.utc).isoformat()
    all_hourly: list[dict] = []
    all_daily: list[dict] = []
    errors = 0

    batches = list(chunk_locations(locations, BATCH_SIZE))
    log.info(
        f"Coletando {start_date} → {end_date} para {len(locations)} municípios "
        f"({len(batches)} lotes de até {BATCH_SIZE})..."
    )

    with build_session() as session:
        for idx, batch in enumerate(batches, start=1):
            try:
                payloads = fetch_forecast_batch(session, batch, start_date, end_date)
                for loc, raw in zip(batch, payloads):
                    all_hourly.extend(iter_hourly(raw, loc["id"], extracted_at))
                    all_daily.extend(iter_daily(raw, loc["id"], extracted_at))
                log.info(f"  ✓ Lote {idx}/{len(batches)} ({len(batch)} municípios)")
            except requests.HTTPError as e:
                status = e.response.status_code if e.response is not None else "?"
                log.error(f"  ✗ Lote {idx}/{len(batches)} — HTTP {status}")
                errors += len(batch)
            except Exception as e:
                log.error(f"  ✗ Lote {idx}/{len(batches)} — {e}")
                errors += len(batch)

    failure_rate = errors / len(locations) if locations else 1.0
    if not all_daily or failure_rate > MAX_FAILURE_RATE:
        log.error(
            f"Coleta abortada ANTES de alterar o BigQuery: "
            f"erros={errors}/{len(locations)} ({failure_rate:.1%}), "
            f"limite={MAX_FAILURE_RATE:.1%}, daily={len(all_daily)}."
        )
        sys.exit(1)

    client = get_bq_client()
    log.info(f"Preparando dataset {GCP_PROJECT}.{BQ_DATASET}...")
    ensure_dataset(client)
    ensure_table(client, "open_meteo_daily")
    ensure_table(client, "open_meteo_hourly")

    # Só substitui a janela no BigQuery após coleta validada (evita perda de dados)
    delete_window(client, "open_meteo_daily", start_date, end_date)
    delete_window(client, "open_meteo_hourly", start_date, end_date)

    insert_rows(client, "open_meteo_daily", all_daily)
    insert_rows(client, "open_meteo_hourly", all_hourly)

    log.info(
        f"Ingestão concluída — daily: {len(all_daily)}, "
        f"hourly: {len(all_hourly)}, erros: {errors}/{len(locations)}"
    )


def main() -> None:
    parser = argparse.ArgumentParser(description="Ingestão Open-Meteo → BigQuery")
    parser.add_argument(
        "--days",
        type=int,
        default=2,
        help="Janela de coleta em dias (padrão: 2)",
    )
    parser.add_argument("--start", default=None, help="Data inicial backfill: YYYY-MM-DD")
    parser.add_argument("--end", default=None, help="Data final backfill: YYYY-MM-DD")
    args = parser.parse_args()

    if args.start and args.end:
        run(args.start, args.end)
    else:
        end = date.today().isoformat()
        start = (date.today() - timedelta(days=args.days)).isoformat()
        run(start, end)


if __name__ == "__main__":
    main()

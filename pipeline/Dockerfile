FROM python:3.11-slim

RUN apt-get update && apt-get install -y --no-install-recommends \
    git \
    curl \
    && rm -rf /var/lib/apt/lists/*

COPY pipeline/requirements.txt /tmp/requirements.txt
RUN pip install --no-cache-dir -r /tmp/requirements.txt && rm /tmp/requirements.txt

WORKDIR /app

# Copia o pipeline e o projeto dbt
COPY pipeline/ /app/pipeline/
COPY dbt/      /app/dbt/

# Usa o profiles.yml.example como profiles.yml do container.
# Valores sensíveis são injetados em runtime via variáveis de ambiente.
RUN cp /app/pipeline/dbt_profiles.yml.example /app/pipeline/profiles.yml

# Instala pacotes dbt no build da imagem (evita download em todo run do cron)
RUN dbt deps --project-dir /app/dbt --profiles-dir /app/pipeline --no-use-colors

CMD ["bash", "/app/pipeline/run_pipeline.sh"]

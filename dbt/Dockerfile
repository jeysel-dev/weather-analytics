# LEGADO: não é usado pelo pipeline nem pelo CI. O perfil e a imagem em uso são
# pipeline/dbt_profiles.yml.example e pipeline/Dockerfile (ver dbt/README.md).
FROM python:3.12-slim

RUN apt-get update && apt-get install -y git && rm -rf /var/lib/apt/lists/*

RUN pip install --no-cache-dir \
    dbt-postgres==1.* \
    dbt-bigquery==1.*

WORKDIR /dbt

ENTRYPOINT ["dbt"]

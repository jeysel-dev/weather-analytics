"""Stubs leves para rodar testes unitários do pipeline sem credencial nem SDK GCP local."""

import sys
from types import ModuleType
from unittest.mock import MagicMock

if "google.cloud.bigquery" not in sys.modules:
    try:
        import google.cloud.bigquery  # noqa: F401
    except ImportError:
        google_mod = sys.modules.setdefault("google", ModuleType("google"))
        cloud_mod = sys.modules.setdefault("google.cloud", ModuleType("google.cloud"))
        bq_mod = MagicMock()
        oauth2_mod = sys.modules.setdefault("google.oauth2", ModuleType("google.oauth2"))
        sa_mod = MagicMock()

        google_mod.cloud = cloud_mod
        google_mod.oauth2 = oauth2_mod
        cloud_mod.bigquery = bq_mod
        oauth2_mod.service_account = sa_mod

        sys.modules["google.cloud.bigquery"] = bq_mod
        sys.modules["google.oauth2.service_account"] = sa_mod

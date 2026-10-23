"""Настройки сервиса из переменных окружения с префиксом ``ML_``."""

from __future__ import annotations

from pathlib import Path
from typing import Literal

from pydantic import Field
from pydantic_settings import BaseSettings, SettingsConfigDict


class Settings(BaseSettings):
    model_config = SettingsConfigDict(env_prefix="ML_", extra="ignore")

    # Каталог распакованного артефакта модели (artifact.json + model/)
    artifact_dir: Path = Path("/opt/model/phishdet-model-v1.0.0")
    log_level: Literal["DEBUG", "INFO", "WARNING", "ERROR"] = "INFO"
    # Потоки PyTorch на один запрос: запросы и так обрабатываются параллельно
    torch_threads: int = Field(default=1, ge=1, le=64)

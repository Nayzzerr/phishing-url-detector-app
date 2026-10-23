"""Запуск сервиса: ``python -m ml_service``."""

from __future__ import annotations

import uvicorn

from ml_service.app import create_app
from ml_service.logging_setup import configure_logging
from ml_service.settings import Settings


def main() -> None:
    settings = Settings()
    configure_logging(settings.log_level)
    uvicorn.run(
        create_app(settings),
        host="0.0.0.0",  # noqa: S104 — сервис слушает внутреннюю сеть контейнеров
        port=8000,
        log_config=None,
        access_log=False,
        timeout_graceful_shutdown=10,
    )


if __name__ == "__main__":
    main()

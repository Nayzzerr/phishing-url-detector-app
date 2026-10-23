from __future__ import annotations

import json
import logging

from ml_service.logging_setup import JsonFormatter


def test_json_formatter_includes_extra_fields() -> None:
    record = logging.makeLogRecord(
        {"name": "t", "levelname": "INFO", "msg": "запрос", "args": (), "status": 200}
    )
    payload = json.loads(JsonFormatter().format(record))
    assert payload["msg"] == "запрос"
    assert payload["status"] == 200
    assert payload["level"] == "INFO"

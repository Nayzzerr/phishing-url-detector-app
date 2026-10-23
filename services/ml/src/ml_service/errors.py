"""Единый формат ошибок: RFC 9457 problem+json, без внутренних подробностей наружу."""

from __future__ import annotations

import logging

from fastapi import FastAPI, Request, status
from fastapi.exceptions import RequestValidationError
from fastapi.responses import JSONResponse
from starlette.exceptions import HTTPException

from ml_service.classifier import InvalidURLError
from ml_service.schemas import Problem

log = logging.getLogger(__name__)

PROBLEM_JSON = "application/problem+json"


def problem(status_code: int, title: str, detail: str = "") -> JSONResponse:
    body = Problem(title=title, status=status_code, detail=detail)
    return JSONResponse(body.model_dump(), status_code=status_code, media_type=PROBLEM_JSON)


async def _invalid_url(_: Request, error: Exception) -> JSONResponse:
    return problem(status.HTTP_422_UNPROCESSABLE_CONTENT, "Адрес нельзя оценить", str(error))


async def _validation(_: Request, error: Exception) -> JSONResponse:
    items = error.errors() if isinstance(error, RequestValidationError) else []
    fields = "; ".join(f"{'.'.join(str(p) for p in item['loc'])}: {item['msg']}" for item in items)
    return problem(status.HTTP_422_UNPROCESSABLE_CONTENT, "Некорректный запрос", fields)


async def _http(_: Request, error: Exception) -> JSONResponse:
    if not isinstance(error, HTTPException):
        return problem(status.HTTP_500_INTERNAL_SERVER_ERROR, "Внутренняя ошибка сервиса")
    return problem(error.status_code, str(error.detail))


async def _unexpected(request: Request, error: Exception) -> JSONResponse:
    log.error("необработанная ошибка", exc_info=error, extra={"path": request.url.path})
    return problem(status.HTTP_500_INTERNAL_SERVER_ERROR, "Внутренняя ошибка сервиса")


def install(app: FastAPI) -> None:
    app.add_exception_handler(InvalidURLError, _invalid_url)
    app.add_exception_handler(RequestValidationError, _validation)
    app.add_exception_handler(HTTPException, _http)
    app.add_exception_handler(Exception, _unexpected)

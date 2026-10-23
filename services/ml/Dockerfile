# syntax=docker/dockerfile:1.7
ARG PYTHON_IMAGE=python:3.12-slim-trixie

# --- артефакт модели: скачивается из GitHub Releases с проверкой sha256 ---
FROM ${PYTHON_IMAGE} AS model
ARG MODEL_URL=https://github.com/Nayzzerr/phishing-url-detector/releases/download/v1.0.0/phishdet-model-v1.0.0.zip
ARG MODEL_SHA256=790882e72f6c0e2b53015f04f66eb1a98abbc42176fef3b9fd21ba4e3ced239d
ADD --checksum=sha256:${MODEL_SHA256} ${MODEL_URL} /tmp/model.zip
RUN python -m zipfile -e /tmp/model.zip /opt/model

# --- зависимости по uv.lock в отдельное окружение /opt/venv ---
FROM ${PYTHON_IMAGE} AS build
# git нужен uv, чтобы получить пакет phishdet из репозитория по тегу
RUN apt-get update \
    && apt-get install -y --no-install-recommends git \
    && rm -rf /var/lib/apt/lists/* \
    && pip install --no-cache-dir uv==0.13.5
ENV UV_COMPILE_BYTECODE=1 \
    UV_LINK_MODE=copy \
    UV_PYTHON_DOWNLOADS=never \
    UV_PROJECT_ENVIRONMENT=/opt/venv
WORKDIR /src
# сначала только зависимости: слой кешируется, пока не меняется uv.lock
COPY pyproject.toml uv.lock README.md ./
RUN --mount=type=cache,target=/root/.cache/uv uv sync --frozen --no-dev --no-install-project
COPY src ./src
RUN --mount=type=cache,target=/root/.cache/uv uv sync --frozen --no-dev --no-editable

# --- итоговый образ: только окружение, код и модель; запуск не от root ---
FROM ${PYTHON_IMAGE} AS runtime
# libgomp1 — OpenMP для LightGBM
RUN apt-get update \
    && apt-get install -y --no-install-recommends libgomp1 \
    && rm -rf /var/lib/apt/lists/* \
    && useradd --system --uid 10001 --no-create-home app
ENV PATH=/opt/venv/bin:$PATH \
    PYTHONDONTWRITEBYTECODE=1 \
    PYTHONUNBUFFERED=1 \
    OMP_NUM_THREADS=1 \
    ML_ARTIFACT_DIR=/opt/model/phishdet-model-v1.0.0
COPY --from=build /opt/venv /opt/venv
COPY --from=model /opt/model /opt/model
USER app
EXPOSE 8000
# запуск интерпретатора для проверки занимает время, поэтому таймаут с запасом
HEALTHCHECK --interval=20s --timeout=10s --start-period=90s --retries=3 \
    CMD ["python", "-c", "import urllib.request as r; r.urlopen('http://127.0.0.1:8000/health/ready', timeout=2)"]
CMD ["python", "-m", "ml_service"]

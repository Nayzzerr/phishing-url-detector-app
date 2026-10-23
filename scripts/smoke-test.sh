#!/usr/bin/env bash
# Сквозная проверка развёрнутого сервиса: страница, заголовки, API, модель, история.
#
#   scripts/smoke-test.sh                          # локально, http://localhost:8080
#   scripts/smoke-test.sh https://example.org      # на сервере
set -euo pipefail

BASE="${1:-http://localhost:8080}"
BASE="${BASE%/}"

fail() { echo "ОШИБКА: $*" >&2; exit 1; }
step() { printf '• %s… ' "$1"; }
ok() { echo "ok"; }

post_check() {
  curl -fsS -X POST "$BASE/api/v1/checks" -H 'Content-Type: application/json' -d "{\"url\":\"$1\"}"
}

step "главная страница"
curl -fsS "$BASE/" | grep -q "Проверка ссылки на фишинг" || fail "страница не отдаётся"
ok

step "заголовки безопасности"
headers=$(curl -fsSI "$BASE/")
grep -qi "^content-security-policy:" <<<"$headers" || fail "нет Content-Security-Policy"
grep -qi "^x-content-type-options: nosniff" <<<"$headers" || fail "нет X-Content-Type-Options"
ok

step "сведения о модели"
curl -fsS "$BASE/api/v1/model" | grep -q '"version":"1.0.0"' || fail "API не отдаёт сведения о модели"
ok

step "фишинговый адрес распознан"
response=$(post_check "http://paypa1-login-secure.com/verify")
grep -q '"is_phishing":true' <<<"$response" || fail "ожидался фишинг: $response"
ok

step "легитимный адрес пропущен"
response=$(post_check "https://www.wikipedia.org/wiki/URL")
grep -q '"is_phishing":false' <<<"$response" || fail "ожидался легитимный адрес: $response"
ok

step "некорректный адрес отклонён (422)"
code=$(curl -s -o /dev/null -w '%{http_code}' -X POST "$BASE/api/v1/checks" \
  -H 'Content-Type: application/json' -d '{"url":"http://"}')
[[ "$code" == 422 ]] || fail "ожидался код 422, получен $code"
ok

step "проверка попала в историю"
curl -fsS "$BASE/api/v1/checks?limit=5" | grep -q '"host":"wikipedia.org"' || fail "в истории нет проверки"
ok

echo "Все проверки пройдены: $BASE"

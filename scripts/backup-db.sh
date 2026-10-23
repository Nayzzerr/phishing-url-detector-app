#!/usr/bin/env bash
# Резервная копия базы: сжатый дамп в backups/, хранятся 14 последних копий.
# Для ежедневного запуска добавьте в crontab сервера:
#   0 3 * * * cd /opt/phishing-url-detector-app && scripts/backup-db.sh >> backups/backup.log 2>&1
#
# Восстановление:
#   gunzip -c backups/<файл>.sql.gz | docker compose exec -T db sh -c 'psql -U "$POSTGRES_USER" -d "$POSTGRES_DB"'
set -euo pipefail
cd "$(dirname "$0")/.."

mkdir -p backups
file="backups/db-$(date +%Y%m%d-%H%M%S).sql.gz"
docker compose exec -T db sh -c 'pg_dump -U "$POSTGRES_USER" -d "$POSTGRES_DB" --clean --if-exists' | gzip > "$file"
ls -1t backups/*.sql.gz | tail -n +15 | xargs -r rm --
echo "резервная копия: $file ($(du -h "$file" | cut -f1))"

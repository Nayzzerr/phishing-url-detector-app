# Развёртывание в облаке

Сервис разворачивается на одной облачной виртуальной машине (ВМ) с Docker Compose. Ниже —
порядок для Yandex Cloud; у других провайдеров (VK Cloud, Selectel, Timeweb Cloud и т. п.)
шаги те же, отличаются только названия пунктов меню.

## 1. Виртуальная машина

Compute Cloud → «Создать ВМ»:

| Параметр | Значение |
|---|---|
| Образ | Ubuntu 24.04 LTS |
| Ресурсы | 2 vCPU, 4 ГБ RAM (модель занимает около 0,6 ГБ, сборка образа — больше) |
| Диск | 20 ГБ SSD |
| Сеть | публичный IP-адрес; лучше зарезервировать статический, чтобы адрес не менялся после перезапуска |
| Доступ | SSH-ключ (вход по паролю не нужен) |

Группа безопасности (правила входящего трафика):

| Порт | Протокол | Источник | Назначение |
|---|---|---|---|
| 22 | TCP | свой IP-адрес | администрирование по SSH |
| 80 | TCP | 0.0.0.0/0 | HTTP: выпуск сертификата и перенаправление на HTTPS |
| 443 | TCP и UDP | 0.0.0.0/0 | HTTPS (UDP — HTTP/3) |

Исходящий трафик разрешён полностью.

## 2. Docker

```bash
ssh <пользователь>@<IP>
curl -fsSL https://get.docker.com | sudo sh
sudo usermod -aG docker $USER && exit   # перезайти, чтобы группа применилась
```

## 3. Код и настройки

```bash
sudo git clone https://github.com/Nayzzerr/phishing-url-detector-app /opt/phishing-url-detector-app
sudo chown -R $USER: /opt/phishing-url-detector-app
cd /opt/phishing-url-detector-app
cp .env.example .env
```

В `.env`:

```ini
# имя сайта: свой домен (A-запись на IP сервера) или бесплатное имя sslip.io из IP через дефисы
SITE_ADDRESS=203-0-113-10.sslip.io
HTTP_PORT=80
HTTPS_PORT=443
POSTGRES_PASSWORD=<вывод openssl rand -hex 24>
```

Имя `*.sslip.io` указывает на IP-адрес, записанный в нём самом, поэтому свой домен не обязателен:
Caddy получит для такого имени настоящий сертификат Let's Encrypt.

## 4. Запуск и проверка

```bash
docker compose up -d --build --wait
docker compose ps                                   # все сервисы в состоянии healthy
scripts/smoke-test.sh https://203-0-113-10.sslip.io # сквозная проверка
```

## 5. Обслуживание

| Задача | Команда |
|---|---|
| обновление до новой версии | `git pull && docker compose up -d --build --wait && docker image prune -f` |
| журналы | `docker compose logs -f --tail=100 api` |
| резервная копия базы | `scripts/backup-db.sh` (для ежедневного запуска — строка cron в начале скрипта) |
| остановка без потери данных | `docker compose down` |

Контейнеры запускаются с политикой `restart: unless-stopped`, поэтому после перезагрузки ВМ
сервис поднимается сам.

## Если что-то пошло не так

| Симптом | Причина и решение |
|---|---|
| сайт не открывается по HTTPS | не открыты порты 80/443 в группе безопасности или `SITE_ADDRESS` не совпадает с IP; смотреть `docker compose logs web` |
| `POSTGRES_PASSWORD` required | не создан `.env` или в нём нет пароля |
| `api` не становится healthy | база или ML-сервис ещё стартуют: `docker compose logs api ml db` |
| ответ «Модель временно недоступна» | ML-сервис перезапускается или не хватает памяти: `docker compose logs ml`, `docker stats` |
| «Слишком много запросов» | сработало ограничение частоты; параметры `RATE_LIMIT_RPS` и `RATE_LIMIT_BURST` в `.env` |

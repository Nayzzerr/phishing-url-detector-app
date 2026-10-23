# syntax=docker/dockerfile:1.7
FROM caddy:2.11.7-alpine
COPY Caddyfile /etc/caddy/Caddyfile
COPY site /srv
# Ошибка в конфигурации обнаруживается при сборке, а не при запуске на сервере
RUN caddy validate --config /etc/caddy/Caddyfile --adapter caddyfile
EXPOSE 80 443

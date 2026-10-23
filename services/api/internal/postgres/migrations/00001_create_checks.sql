-- +goose Up
-- История проверок. Полный URL не хранится: путь и параметры могут содержать
-- личные данные, а модель оценивает только имя хоста.
CREATE TABLE checks (
    id            uuid PRIMARY KEY DEFAULT uuidv7(),  -- uuidv7 упорядочен по времени (PostgreSQL 18)
    host          text             NOT NULL CHECK (length(host) BETWEEN 1 AND 253),
    score         double precision NOT NULL CHECK (score BETWEEN 0 AND 1),
    is_phishing   boolean          NOT NULL,
    threshold     double precision NOT NULL CHECK (threshold BETWEEN 0 AND 1),
    model_version text             NOT NULL,
    reasons       jsonb            NOT NULL DEFAULT '[]',
    indicators    jsonb            NOT NULL DEFAULT '[]',
    created_at    timestamptz      NOT NULL DEFAULT now()
);

CREATE INDEX checks_created_at_idx ON checks (created_at DESC);

-- +goose Down
DROP TABLE checks;

-- Tentativa ignorada sai da fila, mas continua registrada: o contato só recebe a apresentação uma vez.
ALTER TABLE unauthorized_attempts ADD COLUMN ignored BOOLEAN NOT NULL DEFAULT FALSE;

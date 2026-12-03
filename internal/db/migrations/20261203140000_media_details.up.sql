-- O histórico guarda só os dados da transcrição. file_path e extracted_text só
-- existem em registros antigos, até o bot iniciar e esvaziá-los (EraseOldContent).
ALTER TABLE processed_media
    ALTER COLUMN file_path SET DEFAULT '',
    ADD COLUMN audio_bytes INTEGER,
    ADD COLUMN audio_seconds INTEGER,
    ADD COLUMN transcription_seconds REAL,
    ADD COLUMN language TEXT;

ALTER TABLE processed_media
    ALTER COLUMN file_path DROP DEFAULT,
    DROP COLUMN audio_bytes,
    DROP COLUMN audio_seconds,
    DROP COLUMN transcription_seconds,
    DROP COLUMN language;

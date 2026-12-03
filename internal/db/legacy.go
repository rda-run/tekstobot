package db

import (
	"bytes"
	"encoding/binary"
	"errors"
	"io/fs"
	"os"
)

// EraseOldContent apaga os áudios e textos que versões antigas guardavam, anotando antes
// o tamanho e a duração de cada áudio. Depois da primeira vez não há mais o que apagar.
func (r *Repository) EraseOldContent() error {
	type record struct {
		id   int
		path string
	}
	records, err := list(r.db, func(m *record) []any { return []any{&m.id, &m.path} },
		"SELECT id, file_path FROM processed_media WHERE file_path <> '' OR extracted_text IS NOT NULL")
	if err != nil {
		return err
	}
	for _, m := range records {
		audio, err := os.ReadFile(m.path)
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
		_, err = r.db.Exec(`
			UPDATE processed_media
			SET audio_bytes = COALESCE(audio_bytes, NULLIF($1, 0)), audio_seconds = COALESCE(audio_seconds, NULLIF($2, 0)),
			    file_path = '', extracted_text = NULL
			WHERE id = $3
		`, len(audio), opusSeconds(audio), m.id)
		if err != nil {
			return err
		}
	}
	// A pasta inteira: há áudios que já não têm registro.
	return os.RemoveAll("data/media")
}

// opusSeconds lê a duração de um áudio Ogg Opus, o formato das mensagens de voz, ou devolve 0.
// A última página do arquivo traz o total de amostras, sempre a 48 kHz.
func opusSeconds(audio []byte) int {
	i := bytes.LastIndex(audio, []byte("OggS"))
	if i < 0 || len(audio) < i+14 || !bytes.Contains(audio, []byte("OpusHead")) {
		return 0
	}
	seconds := binary.LittleEndian.Uint64(audio[i+6:]) / 48000
	if seconds > 24*60*60 {
		return 0 // página inválida
	}
	return int(seconds)
}

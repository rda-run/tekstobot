package db

import (
	"encoding/binary"
	"testing"
)

func TestOpusSeconds(t *testing.T) {
	page := func(samples uint64) []byte {
		return binary.LittleEndian.AppendUint64([]byte("OggS\x00\x00"), samples)
	}
	head := append(page(0), "OpusHead"...)
	for name, c := range map[string]struct {
		audio []byte
		want  int
	}{
		"42 segundos":     {append(head, page(42*48000)...), 42},
		"página inválida": {append(head, page(1<<64-1)...), 0},
		"cortado":         {append(head, "OggS"...), 0},
		"outro formato":   {[]byte("ID3 mp3"), 0},
		"sem arquivo":     {nil, 0},
	} {
		if got := opusSeconds(c.audio); got != c.want {
			t.Errorf("%s: got %d, want %d", name, got, c.want)
		}
	}
}

package ai

import (
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func whisperServerStub(t *testing.T, transcribe http.HandlerFunc) string {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", func(http.ResponseWriter, *http.Request) {})
	mux.HandleFunc("POST /v1/audio/transcriptions", transcribe)
	ts := httptest.NewServer(mux)
	t.Cleanup(ts.Close)
	return ts.URL
}

func TestWhisperFailsOverToNextServer(t *testing.T) {
	broken := whisperServerStub(t, func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "boom", http.StatusInternalServerError)
	})
	working := whisperServerStub(t, func(w http.ResponseWriter, r *http.Request) {
		f, _, err := r.FormFile("file")
		if err != nil {
			t.Errorf("missing file: %v", err)
			return
		}
		if audio, _ := io.ReadAll(f); string(audio) != "audio-bytes" {
			t.Errorf("unexpected audio: %q", audio)
		}
		w.Write([]byte(`{"text":"hello"}`))
	})

	got, err := NewWhisperClient([]string{broken, working}, time.Hour).Transcribe([]byte("audio-bytes"))
	if err != nil || got != "hello" {
		t.Errorf("got %q, %v", got, err)
	}
}

// Sem nenhum servidor, o usuário precisa receber um erro, não uma transcrição vazia.
func TestWhisperWithoutServers(t *testing.T) {
	if _, err := NewWhisperClient(nil, time.Hour).Transcribe([]byte("audio-bytes")); err == nil {
		t.Error("expected an error")
	}
}

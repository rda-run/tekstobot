package ai

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestCloudflareTranscribe(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer token-abc" {
			w.WriteHeader(http.StatusUnauthorized)
			w.Write([]byte(`{"success":false,"errors":[{"code":10000,"message":"authentication error"}]}`))
			return
		}
		var body struct {
			Audio    []byte
			Language string
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil || string(body.Audio) != "audio-bytes" || body.Language != "en" {
			t.Errorf("unexpected body: %+v (%v)", body, err)
		}
		w.Write([]byte(`{"success":true,"result":{"text":"hello","transcription_info":{"language":"en"}}}`))
	}))
	defer ts.Close()

	client := NewCloudflareClient("acc-123", "token-abc", "en")
	client.url = ts.URL
	if got, err := client.Transcribe([]byte("audio-bytes")); err != nil || got != (Result{"hello", "en"}) {
		t.Errorf("got %+v, %v", got, err)
	}

	client.token = "wrong"
	if _, err := client.Transcribe([]byte("audio-bytes")); err == nil || !strings.Contains(err.Error(), "authentication error") {
		t.Errorf("expected the API error, got %v", err)
	}
}

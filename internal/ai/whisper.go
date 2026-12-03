package ai

import (
	"bytes"
	"errors"
	"log"
	"mime/multipart"
	"net/http"
	"sync/atomic"
	"time"
)

// O mesmo modelo que os containers carregam (MODEL_NAME em deploy/*.container e no Makefile).
const whisperModel = "medium"

// ponytail: teto fixo de 1h por transcrição só para um servidor travado não
// prender a goroutine para sempre; virar config se áudios longos em CPU estourarem.
var whisperHTTP = &http.Client{Timeout: time.Hour}

var healthHTTP = &http.Client{Timeout: 5 * time.Second}

type WhisperClient struct {
	servers []*whisperServer // em ordem de prioridade
}

type whisperServer struct {
	url  string
	down atomic.Bool
}

func NewWhisperClient(urls []string, healthInterval time.Duration) *WhisperClient {
	c := &WhisperClient{}
	for _, url := range urls {
		s := &whisperServer{url: url}
		c.servers = append(c.servers, s)
		go s.watchHealth(healthInterval)
	}
	return c
}

func (s *whisperServer) watchHealth(interval time.Duration) {
	for {
		resp, err := healthHTTP.Get(s.url + "/health")
		if err == nil {
			resp.Body.Close()
		}
		down := err != nil || resp.StatusCode >= 400
		if s.down.Swap(down) != down {
			log.Printf("Whisper server %s changed state (down: %t)", s.url, down)
		}
		time.Sleep(interval)
	}
}

// Transcribe tenta os servidores no ar, um por vez, até um responder.
func (c *WhisperClient) Transcribe(audio []byte) (Result, error) {
	var form bytes.Buffer
	w := multipart.NewWriter(&form)
	w.WriteField("model", whisperModel)
	w.WriteField("response_format", "verbose_json") // o "json" não traz o idioma
	file, err := w.CreateFormFile("file", "audio.ogg")
	if err != nil {
		return Result{}, err
	}
	file.Write(audio)
	w.Close()

	err = errors.New("nenhum servidor Whisper está disponível")
	for _, s := range c.servers {
		if s.down.Load() {
			continue
		}
		var result Result
		if result, err = s.transcribe(w.FormDataContentType(), form.Bytes()); err == nil {
			return result, nil
		}
		log.Printf("Whisper server %s failed: %v", s.url, err)
	}
	return Result{}, err
}

func (s *whisperServer) transcribe(contentType string, form []byte) (Result, error) {
	req, err := http.NewRequest(http.MethodPost, s.url+"/v1/audio/transcriptions", bytes.NewReader(form))
	if err != nil {
		return Result{}, err
	}
	req.Header.Set("Content-Type", contentType)

	var result Result
	err = do(whisperHTTP, req, &result)
	return result, err
}

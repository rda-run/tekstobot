// Package ai transcreve áudio, por servidores Whisper ou pelo Cloudflare Workers AI.
package ai

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
)

type Transcriber interface {
	Transcribe(audio []byte) (Result, error)
}

type Result struct {
	Text     string
	Language string // identificado no áudio, como "pt"
}

// do envia a requisição e decodifica o JSON da resposta em out.
func do(client *http.Client, req *http.Request, out any) error {
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		return fmt.Errorf("a transcrição falhou: status %d: %s", resp.StatusCode, body)
	}
	if err := json.NewDecoder(resp.Body).Decode(out); err != nil {
		return fmt.Errorf("o servidor de transcrição enviou uma resposta inválida: %w", err)
	}
	return nil
}

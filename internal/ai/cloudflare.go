package ai

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"time"
)

var cloudflareHTTP = &http.Client{Timeout: 5 * time.Minute}

type CloudflareClient struct {
	url      string
	token    string
	language string // vazio: detecção automática
}

func NewCloudflareClient(accountID, apiToken, language string) *CloudflareClient {
	return &CloudflareClient{
		url:      "https://api.cloudflare.com/client/v4/accounts/" + accountID + "/ai/run/@cf/openai/whisper-large-v3-turbo",
		token:    apiToken,
		language: language,
	}
}

func (c *CloudflareClient) Transcribe(audio []byte) (Result, error) {
	body, err := json.Marshal(struct {
		Audio    []byte `json:"audio"` // vai em base64
		Language string `json:"language,omitempty"`
	}{audio, c.language})
	if err != nil {
		return Result{}, err
	}
	req, err := http.NewRequest(http.MethodPost, c.url, bytes.NewReader(body))
	if err != nil {
		return Result{}, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+c.token)

	var out struct {
		Success bool
		Result  struct {
			Text string
			Info struct{ Language string } `json:"transcription_info"`
		}
		Errors json.RawMessage
	}
	if err := do(cloudflareHTTP, req, &out); err != nil {
		return Result{}, err
	}
	if !out.Success {
		return Result{}, fmt.Errorf("a transcrição falhou: %s", out.Errors)
	}
	return Result{out.Result.Text, out.Result.Info.Language}, nil
}

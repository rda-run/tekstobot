// Package config lê e valida as variáveis de ambiente (ver .env.example).
package config

import (
	"cmp"
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/joho/godotenv"

	"tekstobot/internal/auth"
)

type Config struct {
	DatabaseDSN string
	AdminPhone  string
	Port        string

	// Com Cloudflare nil, a transcrição usa os servidores Whisper.
	WhisperURLs           []string
	WhisperHealthInterval time.Duration
	Cloudflare            *Cloudflare

	OIDC *auth.Config // nil quando o painel é aberto
}

type Cloudflare struct {
	AccountID, APIToken, Language string
}

func Load() (*Config, error) {
	// Só em desenvolvimento há .env; em produção o systemd entrega /etc/tekstobot.env.
	godotenv.Load()

	password, ok := os.LookupEnv("DB_PASSWORD") // pode ser vazia ou ter espaços nas pontas
	if !ok {
		password = "postgres"
	}
	port := env("PORT", "8080")
	cfg := &Config{
		DatabaseDSN: dsn(
			"host", env("DB_HOST", "localhost"),
			"port", env("DB_PORT", "5432"),
			"user", env("DB_USER", "postgres"),
			"password", password,
			"dbname", env("DB_NAME", "tekstobot"),
			"sslmode", "disable",
		),
		AdminPhone: env("ADMIN_PHONE", ""),
		Port:       port,
	}

	switch backend := strings.ToLower(env("TRANSCRIBER_BACKEND", "local")); backend {
	case "local":
		for u := range strings.SplitSeq(env("WHISPER_URL", "http://localhost:8000"), ",") {
			if u = strings.TrimRight(strings.TrimSpace(u), "/"); u != "" {
				cfg.WhisperURLs = append(cfg.WhisperURLs, u)
			}
		}
		cfg.WhisperHealthInterval = envDuration("WHISPER_HEALTH_INTERVAL", 30, time.Second)
	case "cloudflare":
		cfg.Cloudflare = &Cloudflare{
			AccountID: env("CLOUDFLARE_ACCOUNT_ID", ""),
			APIToken:  env("CLOUDFLARE_API_TOKEN", ""),
			Language:  env("CLOUDFLARE_WHISPER_LANGUAGE", ""),
		}
		if cfg.Cloudflare.AccountID == "" || cfg.Cloudflare.APIToken == "" {
			return nil, errors.New("TRANSCRIBER_BACKEND=cloudflare requires CLOUDFLARE_ACCOUNT_ID and CLOUDFLARE_API_TOKEN")
		}
	default:
		return nil, fmt.Errorf("invalid TRANSCRIBER_BACKEND value %q (supported: local, cloudflare)", backend)
	}

	// Valor inválido impede a partida: ignorá-lo deixaria o painel aberto.
	oidcEnabled, err := strconv.ParseBool(env("OIDC_ENABLED", "false"))
	if err != nil {
		return nil, fmt.Errorf("invalid OIDC_ENABLED: %w", err)
	}
	if oidcEnabled {
		cfg.OIDC = &auth.Config{
			IssuerURL:    env("OIDC_ISSUER_URL", ""),
			ClientID:     env("OIDC_CLIENT_ID", ""),
			ClientSecret: env("OIDC_CLIENT_SECRET", ""),
			RedirectURL:  env("OIDC_REDIRECT_URL", "http://localhost:"+port+"/auth/callback"),
			SessionTTL:   envDuration("OIDC_SESSION_TTL", 24, time.Hour),
		}
		if cfg.OIDC.IssuerURL == "" || cfg.OIDC.ClientID == "" || cfg.OIDC.ClientSecret == "" {
			return nil, errors.New("OIDC_ENABLED=true requires OIDC_ISSUER_URL, OIDC_CLIENT_ID, and OIDC_CLIENT_SECRET")
		}
	}
	return cfg, nil
}

// env devolve a variável sem espaços nas pontas; vazia conta como não definida.
func env(key, fallback string) string {
	return cmp.Or(strings.TrimSpace(os.Getenv(key)), fallback)
}

func envDuration(key string, fallback int, unit time.Duration) time.Duration {
	n, err := strconv.Atoi(env(key, ""))
	if err != nil || n <= 0 {
		n = fallback
	}
	return time.Duration(n) * unit
}

// dsn monta pares no formato key='value' do libpq, escapando os valores
// para que senhas com espaços, aspas ou barras não quebrem a conexão.
func dsn(pairs ...string) string {
	quote := strings.NewReplacer(`\`, `\\`, `'`, `\'`)
	var b strings.Builder
	for i := 0; i < len(pairs); i += 2 {
		fmt.Fprintf(&b, "%s='%s' ", pairs[i], quote.Replace(pairs[i+1]))
	}
	return b.String()
}

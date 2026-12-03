// Package ui serve a interface (web/) e a API JSON que ela usa.
package ui

import (
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"regexp"
	"strconv"
	"time"

	"github.com/skip2/go-qrcode"

	"tekstobot/internal/auth"
	"tekstobot/internal/bot"
	"tekstobot/internal/db"
	"tekstobot/internal/whatsapp"
	"tekstobot/web"
)

type Server struct {
	Repo           *db.Repository
	WA             *whatsapp.Client
	Bot            *bot.Bot
	Auth           *auth.Auth // nil quando o painel é aberto
	Version        string
	MigrationError string // se preenchido, a interface só mostra a tela de manutenção
}

func (s *Server) Start(port string) error {
	log.Printf("Starting UI Server on port %s", port)
	srv := &http.Server{
		Addr:              ":" + port,
		Handler:           s.routes(),
		ReadHeaderTimeout: 10 * time.Second,
	}
	return srv.ListenAndServe()
}

func (s *Server) routes() http.Handler {
	// Tudo que altera estado exige POST/DELETE: o cookie de sessão é SameSite=Lax, então
	// um link GET em outro site conseguiria, por exemplo, autorizar um número.
	api := http.NewServeMux()
	api.Handle("GET /api/info", endpoint(s.info))
	api.Handle("GET /api/status", endpoint(s.status))
	api.Handle("POST /api/whatsapp/reset", endpoint(s.resetWhatsApp))
	api.Handle("GET /api/phones", endpoint(s.listPhones))
	api.Handle("POST /api/phones", endpoint(s.allowPhone))
	api.Handle("DELETE /api/phones/{id}", byID(s.Repo.DeletePhone))
	api.Handle("DELETE /api/attempts/{id}", byID(s.Repo.DeleteAttempt))
	api.Handle("GET /api/media", endpoint(s.listMedia))
	api.Handle("DELETE /api/media/{id}", byID(s.Repo.DeleteMedia))
	api.HandleFunc("GET /api/media/{id}/file", s.mediaFile)

	var protected http.Handler = api
	if s.Auth != nil {
		protected = s.Auth.Require(protected)
	}

	mux := http.NewServeMux()
	mux.Handle("/api/", protected)
	// A interface é pública: sem sessão, a API responde 401 e ela mostra a tela de login.
	mux.Handle("/", http.FileServerFS(web.Files()))
	if s.Auth != nil {
		s.Auth.Register(mux)
	}
	return mux
}

var errBadRequest = errors.New("invalid request")

// endpoint responde com o valor devolvido em JSON (nil: sem conteúdo) ou com o erro,
// que a interface mostra ao usuário.
func endpoint(handle func(*http.Request) (any, error)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		v, err := handle(r)
		switch {
		case errors.Is(err, errBadRequest):
			http.Error(w, err.Error(), http.StatusBadRequest)
		case err != nil:
			log.Printf("%s %s: %v", r.Method, r.URL.Path, err)
			http.Error(w, err.Error(), http.StatusInternalServerError)
		case v == nil:
			w.WriteHeader(http.StatusNoContent)
		default:
			w.Header().Set("Content-Type", "application/json")
			json.NewEncoder(w).Encode(v)
		}
	}
}

func byID(action func(id int) error) http.HandlerFunc {
	return endpoint(func(r *http.Request) (any, error) {
		id, err := strconv.Atoi(r.PathValue("id"))
		if err != nil {
			return nil, errBadRequest
		}
		return nil, action(id)
	})
}

func (s *Server) info(r *http.Request) (any, error) {
	return map[string]any{
		"version":        s.Version,
		"migrationError": s.MigrationError,
		"userName":       auth.UserName(r.Context()),
		"authEnabled":    s.Auth != nil,
	}, nil
}

func (s *Server) status(*http.Request) (any, error) {
	attempts, err := s.Repo.ListAttempts()
	if err != nil {
		return nil, err
	}
	revision, err := s.Repo.MediaRevision()
	if err != nil {
		return nil, err
	}
	var qr []byte // PNG; vai em base64
	if code := s.WA.QR(); code != "" {
		if qr, err = qrcode.Encode(code, qrcode.Medium, 256); err != nil {
			return nil, err
		}
	}
	return map[string]any{
		"connected":     s.WA.Connected(),
		"qr":            qr,
		"attempts":      attempts,
		"mediaRevision": revision,
	}, nil
}

func (s *Server) resetWhatsApp(*http.Request) (any, error) {
	return nil, s.WA.ResetSession()
}

func (s *Server) listPhones(*http.Request) (any, error) {
	return s.Repo.ListPhones()
}

var nonDigits = regexp.MustCompile(`\D`)

func (s *Server) allowPhone(r *http.Request) (any, error) {
	var body struct{ Phone, Description string }
	if err := json.NewDecoder(io.LimitReader(r.Body, 4096)).Decode(&body); err != nil {
		return nil, errBadRequest
	}
	// O WhatsApp identifica o remetente só por dígitos: "+55 (11) 9..." nunca casaria.
	phone := nonDigits.ReplaceAllString(body.Phone, "")
	if phone == "" {
		return nil, errBadRequest
	}
	return nil, s.Bot.Allow(phone, body.Description)
}

func (s *Server) listMedia(*http.Request) (any, error) {
	return s.Repo.ListMedia()
}

func (s *Server) mediaFile(w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.Atoi(r.PathValue("id"))
	path, err := s.Repo.MediaFile(id)
	if err != nil {
		http.Error(w, err.Error(), http.StatusNotFound)
		return
	}
	http.ServeFile(w, r, path)
}

// Package auth protege o painel com login OIDC e guarda as sessões no banco.
package auth

import (
	"context"
	"crypto/rand"
	"database/sql"
	"fmt"
	"log"
	"net/http"
	"strings"
	"time"

	"github.com/coreos/go-oidc/v3/oidc"
	"golang.org/x/oauth2"
)

const (
	sessionCookie = "tekstobot_session"
	stateCookie   = "oidc_state"
)

type Config struct {
	IssuerURL    string
	ClientID     string
	ClientSecret string
	RedirectURL  string
	SessionTTL   time.Duration
}

type Auth struct {
	db         *sql.DB
	oauth2     oauth2.Config
	verifier   *oidc.IDTokenVerifier
	sessionTTL time.Duration
}

func New(cfg *Config, db *sql.DB) (*Auth, error) {
	provider, err := oidc.NewProvider(context.Background(), cfg.IssuerURL)
	if err != nil {
		return nil, fmt.Errorf("oidc provider discovery failed: %w", err)
	}
	return &Auth{
		db: db,
		oauth2: oauth2.Config{
			ClientID:     cfg.ClientID,
			ClientSecret: cfg.ClientSecret,
			RedirectURL:  cfg.RedirectURL,
			Endpoint:     provider.Endpoint(),
			Scopes:       []string{oidc.ScopeOpenID, "profile", "email"},
		},
		verifier:   provider.Verifier(&oidc.Config{ClientID: cfg.ClientID}),
		sessionTTL: cfg.SessionTTL,
	}, nil
}

// ---------- Sessões ----------

func (a *Auth) createSession(email, name string) (id string, err error) {
	if _, err := a.db.Exec("DELETE FROM sessions WHERE expires_at < NOW()"); err != nil {
		log.Printf("Failed to clean expired sessions: %v", err)
	}
	id = rand.Text()
	_, err = a.db.Exec("INSERT INTO sessions (id, email, display_name, expires_at) VALUES ($1, $2, $3, $4)",
		id, email, name, time.Now().Add(a.sessionTTL))
	return id, err
}

// setCookie grava o cookie; ttl negativo o apaga.
func (a *Auth) setCookie(w http.ResponseWriter, name, value string, ttl time.Duration) {
	http.SetCookie(w, &http.Cookie{
		Name:     name,
		Value:    value,
		Path:     "/",
		MaxAge:   int(ttl.Seconds()),
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		// Cookie Secure em app HTTP é descartado pelo navegador e o login nunca completa.
		Secure: strings.HasPrefix(a.oauth2.RedirectURL, "https://"),
	})
}

// ---------- Rotas ----------

// Register adiciona as rotas públicas de login.
func (a *Auth) Register(mux *http.ServeMux) {
	mux.HandleFunc("GET /auth/login", a.login)
	mux.HandleFunc("GET /auth/callback", a.callback)
	mux.HandleFunc("GET /auth/logout", a.logout)
}

func (a *Auth) login(w http.ResponseWriter, r *http.Request) {
	state := rand.Text()
	a.setCookie(w, stateCookie, state, 5*time.Minute)
	http.Redirect(w, r, a.oauth2.AuthCodeURL(state), http.StatusFound)
}

func (a *Auth) callback(w http.ResponseWriter, r *http.Request) {
	state, err := r.Cookie(stateCookie)
	if err != nil || state.Value == "" || r.URL.Query().Get("state") != state.Value {
		http.Error(w, "O pedido de login não é válido ou expirou. Volte ao painel e entre de novo.", http.StatusBadRequest)
		return
	}
	a.setCookie(w, stateCookie, "", -time.Second)

	email, name, err := a.identify(r.Context(), r.URL.Query().Get("code"))
	if err != nil {
		log.Printf("OIDC login failed: %v", err)
		http.Error(w, "O TekstoBot não conseguiu confirmar a sua identidade. Volte ao painel e entre de novo.", http.StatusUnauthorized)
		return
	}
	session, err := a.createSession(email, name)
	if err != nil {
		log.Printf("Failed to create session: %v", err)
		http.Error(w, "O TekstoBot não conseguiu criar a sua sessão. Volte ao painel e entre de novo.", http.StatusInternalServerError)
		return
	}
	a.setCookie(w, sessionCookie, session, a.sessionTTL)
	log.Printf("OIDC login successful: %s (%s)", email, name)
	http.Redirect(w, r, "/", http.StatusFound)
}

// identify troca o código do provedor pela identidade verificada do usuário.
func (a *Auth) identify(ctx context.Context, code string) (email, name string, err error) {
	token, err := a.oauth2.Exchange(ctx, code)
	if err != nil {
		return "", "", err
	}
	rawIDToken, _ := token.Extra("id_token").(string)
	idToken, err := a.verifier.Verify(ctx, rawIDToken)
	if err != nil {
		return "", "", err
	}
	var claims struct{ Email, Name string }
	err = idToken.Claims(&claims)
	return claims.Email, claims.Name, err
}

// logout volta para a interface, que mostra a tela de login. Ir direto para
// /auth/login logaria de novo sozinho enquanto a sessão do provedor durasse.
func (a *Auth) logout(w http.ResponseWriter, r *http.Request) {
	if cookie, err := r.Cookie(sessionCookie); err == nil {
		if _, err := a.db.Exec("DELETE FROM sessions WHERE id = $1", cookie.Value); err != nil {
			log.Printf("Failed to delete session: %v", err)
		}
	}
	a.setCookie(w, sessionCookie, "", -time.Second)
	http.Redirect(w, r, "/", http.StatusFound)
}

type userNameKey struct{}

// Require responde 401 a quem não tem sessão válida.
func (a *Auth) Require(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		cookie, err := r.Cookie(sessionCookie)
		if err != nil {
			http.Error(w, "Entre no TekstoBot para continuar.", http.StatusUnauthorized)
			return
		}
		var name string
		err = a.db.QueryRowContext(r.Context(), "SELECT display_name FROM sessions WHERE id = $1 AND expires_at > NOW()", cookie.Value).Scan(&name)
		if err != nil {
			http.Error(w, "A sua sessão expirou. Entre de novo para continuar.", http.StatusUnauthorized)
			return
		}
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), userNameKey{}, name)))
	})
}

// UserName devolve o nome de quem fez a requisição, ou vazio se o painel for aberto.
func UserName(ctx context.Context) string {
	name, _ := ctx.Value(userNameKey{}).(string)
	return name
}

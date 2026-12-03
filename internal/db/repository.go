package db

import (
	"database/sql"
	"errors"
	"fmt"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"time"
)

const mediaDir = "data/media"

type Repository struct {
	db *sql.DB
}

func NewRepository(db *sql.DB) *Repository {
	return &Repository{db: db}
}

// ---------- Telefones ----------

type Phone struct {
	ID          int    `json:"id"`
	PhoneNumber string `json:"phoneNumber"`
	Description string `json:"description"`
}

func (r *Repository) ListPhones() ([]Phone, error) {
	return list(r.db, func(p *Phone) []any { return []any{&p.ID, &p.PhoneNumber, &p.Description} },
		"SELECT id, phone_number, COALESCE(description, '') FROM allowed_phones ORDER BY id DESC")
}

func (r *Repository) IsPhoneAllowed(phone string) (allowed bool, err error) {
	err = r.db.QueryRow("SELECT EXISTS(SELECT 1 FROM allowed_phones WHERE phone_number = $1)", phone).Scan(&allowed)
	return allowed, err
}

// AllowPhone libera o telefone, tira-o da fila de pendentes e informa se ele estava nela.
func (r *Repository) AllowPhone(phone, description string) (wasPending bool, err error) {
	err = r.db.QueryRow(`
		WITH pending AS (DELETE FROM unauthorized_attempts WHERE phone_number = $1::text RETURNING id),
		     added AS (INSERT INTO allowed_phones (phone_number, description) VALUES ($1::text, $2)
		               ON CONFLICT (phone_number) DO UPDATE SET description = COALESCE(NULLIF(EXCLUDED.description, ''), allowed_phones.description))
		SELECT EXISTS(SELECT 1 FROM pending)
	`, phone, description).Scan(&wasPending)
	return wasPending, err
}

// DeletePhone remove o telefone e, junto (ON DELETE CASCADE), as mídias dele.
func (r *Repository) DeletePhone(id int) error {
	// O SELECT enxerga o snapshot anterior ao DELETE; o cascade roda ao fim do statement.
	return r.deleteWithFiles(`
		WITH del AS (DELETE FROM allowed_phones WHERE id = $1 RETURNING phone_number)
		SELECT pm.file_path FROM processed_media pm JOIN del ON pm.sender_phone = del.phone_number
	`, id)
}

// ---------- Tentativas de telefones não liberados ----------

type Attempt struct {
	ID          int       `json:"id"`
	PhoneNumber string    `json:"phoneNumber"`
	PushName    string    `json:"pushName"`
	LastAttempt time.Time `json:"lastAttempt"`
}

func (r *Repository) ListAttempts() ([]Attempt, error) {
	return list(r.db, func(a *Attempt) []any { return []any{&a.ID, &a.PhoneNumber, &a.PushName, &a.LastAttempt} },
		"SELECT id, phone_number, COALESCE(push_name, ''), last_attempt FROM unauthorized_attempts ORDER BY last_attempt DESC")
}

// SaveAttempt registra a tentativa e informa se é preciso notificar
// (primeira tentativa, ou última há mais de 1 hora). Um único statement atômico,
// usando apenas o relógio do banco.
func (r *Repository) SaveAttempt(phone, name string) (notify bool, err error) {
	err = r.db.QueryRow(`
		WITH prev AS (SELECT last_attempt FROM unauthorized_attempts WHERE phone_number = $1)
		INSERT INTO unauthorized_attempts (phone_number, push_name, last_attempt)
		VALUES ($1, $2, NOW())
		ON CONFLICT (phone_number) DO UPDATE SET
			push_name = EXCLUDED.push_name,
			last_attempt = EXCLUDED.last_attempt
		RETURNING COALESCE((SELECT last_attempt < NOW() - INTERVAL '1 hour' FROM prev), TRUE)
	`, phone, name).Scan(&notify)
	return notify, err
}

func (r *Repository) DeleteAttempt(id int) error {
	_, err := r.db.Exec("DELETE FROM unauthorized_attempts WHERE id = $1", id)
	return err
}

// ---------- Mídias ----------

type Media struct {
	ID            int       `json:"id"`
	MediaType     string    `json:"mediaType"`
	ExtractedText string    `json:"extractedText"`
	SenderPhone   string    `json:"senderPhone"`
	SenderName    string    `json:"senderName"`
	Status        string    `json:"status"` // pending, completed ou error
	ErrorMessage  string    `json:"errorMessage"`
	CreatedAt     time.Time `json:"createdAt"`
}

func (r *Repository) ListMedia() ([]Media, error) {
	return list(r.db, func(m *Media) []any {
		return []any{&m.ID, &m.MediaType, &m.ExtractedText, &m.SenderPhone, &m.SenderName, &m.Status, &m.ErrorMessage, &m.CreatedAt}
	}, `
		SELECT pm.id, pm.media_type, COALESCE(pm.extracted_text, ''), pm.sender_phone, COALESCE(ap.description, ''),
		       pm.status, COALESCE(pm.error_message, ''), pm.created_at
		FROM processed_media pm
		JOIN allowed_phones ap ON pm.sender_phone = ap.phone_number
		ORDER BY pm.id DESC
	`)
}

// MediaRevision muda sempre que uma mídia é criada, concluída ou apagada.
func (r *Repository) MediaRevision() (revision string, err error) {
	err = r.db.QueryRow(`
		SELECT CONCAT_WS('.', MAX(id), COUNT(*), COUNT(*) FILTER (WHERE status = 'pending')) FROM processed_media
	`).Scan(&revision)
	return revision, err
}

// CreateAudio guarda o áudio com a transcrição pendente.
func (r *Repository) CreateAudio(sender string, audio []byte) (id int, err error) {
	if err := os.MkdirAll(mediaDir, 0750); err != nil {
		return 0, err
	}
	path := filepath.Join(mediaDir, fmt.Sprintf("audio_%d.ogg", time.Now().UnixNano()))
	if err := os.WriteFile(path, audio, 0600); err != nil {
		return 0, err
	}
	err = r.db.QueryRow(`
		INSERT INTO processed_media (media_type, file_path, sender_phone, status)
		VALUES ('audio', $1, $2, 'pending')
		RETURNING id
	`, path, sender).Scan(&id)
	if err != nil {
		removeFile(path)
	}
	return id, err
}

// FinishMedia grava o resultado da transcrição: o texto ou o erro.
func (r *Repository) FinishMedia(id int, text string, failure error) error {
	status, message := "completed", ""
	if failure != nil {
		status, message = "error", failure.Error()
	}
	_, err := r.db.Exec("UPDATE processed_media SET extracted_text = $1, status = $2, error_message = $3 WHERE id = $4",
		text, status, message, id)
	return err
}

// FailStalePending marca como erro as mídias que ficaram pendentes porque o
// processo foi encerrado no meio da transcrição. Chamar apenas na inicialização.
func (r *Repository) FailStalePending() error {
	_, err := r.db.Exec(`
		UPDATE processed_media
		SET status = 'error', error_message = 'Transcription interrupted by a service restart.'
		WHERE status = 'pending'
	`)
	return err
}

func (r *Repository) MediaFile(id int) (path string, err error) {
	err = r.db.QueryRow("SELECT file_path FROM processed_media WHERE id = $1", id).Scan(&path)
	return path, err
}

func (r *Repository) DeleteMedia(id int) error {
	return r.deleteWithFiles("DELETE FROM processed_media WHERE id = $1 RETURNING file_path", id)
}

// deleteWithFiles executa um DELETE que devolve os file_path das mídias apagadas e remove os arquivos.
func (r *Repository) deleteWithFiles(query string, id int) error {
	files, err := list(r.db, func(f *string) []any { return []any{f} }, query, id)
	for _, f := range files {
		removeFile(f)
	}
	return err
}

func removeFile(path string) {
	if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
		log.Printf("Failed to remove media file: %v", err)
	}
}

// list devolve todas as linhas da consulta; fields aponta os campos de T na ordem das colunas.
func list[T any](db *sql.DB, fields func(*T) []any, query string, args ...any) ([]T, error) {
	rows, err := db.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	all := []T{} // não nil: vira [] no JSON
	for rows.Next() {
		var v T
		if err := rows.Scan(fields(&v)...); err != nil {
			return all, err
		}
		all = append(all, v)
	}
	return all, rows.Err()
}

package db

import (
	"database/sql"
	"errors"
	"io/fs"
	"log"
	"os"
	"time"
)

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
		"SELECT id, phone_number, COALESCE(push_name, ''), last_attempt FROM unauthorized_attempts WHERE NOT ignored ORDER BY last_attempt DESC")
}

// SaveAttempt põe o contato na fila de pendentes e informa se é a primeira tentativa dele.
func (r *Repository) SaveAttempt(phone, name string) (first bool, err error) {
	// prev enxerga o snapshot anterior ao INSERT.
	err = r.db.QueryRow(`
		WITH prev AS (SELECT 1 FROM unauthorized_attempts WHERE phone_number = $1)
		INSERT INTO unauthorized_attempts (phone_number, push_name, last_attempt)
		VALUES ($1, $2, NOW())
		ON CONFLICT (phone_number) DO UPDATE SET
			push_name = EXCLUDED.push_name,
			last_attempt = EXCLUDED.last_attempt,
			ignored = FALSE
		RETURNING NOT EXISTS (SELECT 1 FROM prev)
	`, phone, name).Scan(&first)
	return first, err
}

// AllowAttempt libera o contato e devolve o telefone dele, ou vazio se já não estava na fila.
func (r *Repository) AllowAttempt(id int) (phone string, err error) {
	err = r.db.QueryRow(`
		WITH attempt AS (DELETE FROM unauthorized_attempts WHERE id = $1 RETURNING phone_number, push_name),
		     allowed AS (INSERT INTO allowed_phones (phone_number, description) SELECT * FROM attempt ON CONFLICT DO NOTHING)
		SELECT COALESCE((SELECT phone_number FROM attempt), '')
	`, id).Scan(&phone)
	return phone, err
}

func (r *Repository) IgnoreAttempt(id int) error {
	_, err := r.db.Exec("UPDATE unauthorized_attempts SET ignored = TRUE WHERE id = $1", id)
	return err
}

// ---------- Mídias ----------

// Media descreve um áudio transcrito. Nem o áudio nem o texto são guardados.
type Media struct {
	ID           int       `json:"id"`
	MediaType    string    `json:"mediaType"`
	SenderPhone  string    `json:"senderPhone"`
	SenderName   string    `json:"senderName"`
	Status       string    `json:"status"` // pending, completed ou error
	ErrorMessage string    `json:"errorMessage"`
	CreatedAt    time.Time `json:"createdAt"`

	// Zerados quando desconhecidos, como nos registros antigos.
	AudioBytes           int     `json:"audioBytes"`
	AudioSeconds         int     `json:"audioSeconds"`
	TranscriptionSeconds float64 `json:"transcriptionSeconds"`
	Language             string  `json:"language"`
}

func (r *Repository) ListMedia() ([]Media, error) {
	return list(r.db, func(m *Media) []any {
		return []any{&m.ID, &m.MediaType, &m.SenderPhone, &m.SenderName, &m.Status, &m.ErrorMessage, &m.CreatedAt,
			&m.AudioBytes, &m.AudioSeconds, &m.TranscriptionSeconds, &m.Language}
	}, `
		SELECT pm.id, pm.media_type, pm.sender_phone, COALESCE(ap.description, ''), pm.status, COALESCE(pm.error_message, ''), pm.created_at,
		       COALESCE(pm.audio_bytes, 0), COALESCE(pm.audio_seconds, 0), COALESCE(pm.transcription_seconds, 0), COALESCE(pm.language, '')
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

// CreateAudio registra um áudio cuja transcrição está começando.
func (r *Repository) CreateAudio(sender string, bytes, seconds int) (id int, err error) {
	err = r.db.QueryRow(`
		INSERT INTO processed_media (media_type, sender_phone, status, audio_bytes, audio_seconds)
		VALUES ('audio', $1, 'pending', $2, $3)
		RETURNING id
	`, sender, bytes, seconds).Scan(&id)
	return id, err
}

// FinishMedia registra o fim da transcrição: o idioma identificado ou o erro.
func (r *Repository) FinishMedia(id int, language string, failure error) error {
	status, message := "completed", ""
	if failure != nil {
		status, message = "error", failure.Error()
	}
	_, err := r.db.Exec(`
		UPDATE processed_media
		SET status = $1, error_message = $2, language = $3, transcription_seconds = EXTRACT(EPOCH FROM NOW() - created_at)
		WHERE id = $4
	`, status, message, language, id)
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

func (r *Repository) DeleteMedia(id int) error {
	return r.deleteWithFiles("DELETE FROM processed_media WHERE id = $1 RETURNING file_path", id)
}

// deleteWithFiles executa um DELETE que devolve os file_path das mídias apagadas e remove
// os arquivos. Só registros antigos têm arquivo.
func (r *Repository) deleteWithFiles(query string, id int) error {
	files, err := list(r.db, func(f *string) []any { return []any{f} }, query, id)
	for _, f := range files {
		if err := os.Remove(f); err != nil && !errors.Is(err, fs.ErrNotExist) {
			log.Printf("Failed to remove media file: %v", err)
		}
	}
	return err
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

// Package bot conversa com os usuários: decide quem é atendido e transcreve os áudios.
package bot

import (
	"fmt"
	"log"

	"tekstobot/internal/ai"
	"tekstobot/internal/db"
	"tekstobot/internal/whatsapp"
)

const (
	introduction = "Olá! Eu sou o TekstoBot 🤖, um robô que transforma mensagens de áudio em texto aqui no WhatsApp.\n\n" +
		"O seu acesso será autorizado por um administrador em breve."
	accessGranted = "Seu acesso ao TekstoBot foi autorizado! 🎉\n\n" +
		"Agora você pode me enviar áudios, e eu respondo com a transcrição.\n\n" +
		"As transcrições são processadas por inteligência artificial e não são perfeitas: enganos podem ocorrer."
)

type Bot struct {
	repo        *db.Repository
	wa          *whatsapp.Client
	transcriber ai.Transcriber
	adminPhone  string // vazio: ninguém é avisado de novos pedidos de acesso
}

func New(repo *db.Repository, wa *whatsapp.Client, transcriber ai.Transcriber, adminPhone string) *Bot {
	return &Bot{repo, wa, transcriber, adminPhone}
}

func (b *Bot) Start() error {
	if err := b.repo.FailStalePending(); err != nil {
		log.Printf("Failed to clean stale pending media: %v", err)
	}
	if err := b.repo.EraseOldContent(); err != nil {
		log.Printf("Failed to erase old audio and text, will retry on the next start: %v", err)
	}
	return b.wa.Start(b.handle)
}

// Allow libera quem está na fila de pendentes e avisa a pessoa.
func (b *Bot) Allow(attemptID int) error {
	phone, err := b.repo.AllowAttempt(attemptID)
	if err == nil && phone != "" {
		b.wa.Notify(phone, accessGranted)
	}
	return err
}

func (b *Bot) handle(msg *whatsapp.Message) {
	allowed, err := b.repo.IsPhoneAllowed(msg.Phone())
	switch {
	case err != nil:
		log.Printf("Failed to check if phone %s is allowed: %v", msg.Phone(), err)
	case !allowed:
		b.requestAccess(msg)
	case msg.HasAudio():
		go b.transcribe(msg)
	}
}

func (b *Bot) requestAccess(msg *whatsapp.Message) {
	phone, name := msg.Phone(), msg.Name()
	log.Printf("Message from phone without access: %s (%s)", phone, name)
	first, err := b.repo.SaveAttempt(phone, name)
	if err != nil {
		log.Printf("Failed to save access attempt: %v", err)
	}
	if !first {
		return
	}
	go msg.Reply(introduction)
	if b.adminPhone != "" {
		b.wa.Notify(b.adminPhone, fmt.Sprintf("⚠️ Novo usuário aguardando autorização no TekstoBot: %s (%s). Acesse a dashboard para aprovar.", name, phone))
	}
}

func (b *Bot) transcribe(msg *whatsapp.Message) {
	msg.Reply("⏳ *Processing...*")

	audio, err := msg.DownloadAudio()
	if err != nil {
		log.Printf("Failed to download audio from %s: %v", msg.Phone(), err)
		msg.Reply("❌ Error: Failed to download media.")
		return
	}

	// O histórico é secundário: falhar ao gravar não impede a resposta.
	id, err := b.repo.CreateAudio(msg.Phone(), len(audio), msg.AudioSeconds())
	if err != nil {
		log.Printf("Failed to record audio: %v", err)
	}
	result, failure := b.transcriber.Transcribe(audio)
	if err := b.repo.FinishMedia(id, result.Language, failure); err != nil {
		log.Printf("Failed to record transcription: %v", err)
	}

	if failure != nil {
		log.Printf("Failed to transcribe audio: %v", failure)
		msg.Reply("❌ Error: Failed to transcribe audio with Whisper.")
		return
	}
	msg.Reply("📝 *Transcription:*\n\n" + result.Text)
}

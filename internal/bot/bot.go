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
	accessGranted = "Seu acesso no TekstoBot foi autorizado! 🎉\nPor favor, reenvie o seu áudio ou mensagem para que eu possa processar."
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
	return b.wa.Start(b.handle)
}

// Allow libera o telefone e avisa quem estava aguardando.
func (b *Bot) Allow(phone, description string) error {
	wasPending, err := b.repo.AllowPhone(phone, description)
	if err == nil && wasPending {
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
	id, err := b.repo.CreateAudio(msg.Phone(), audio)
	if err != nil {
		log.Printf("Failed to save audio: %v", err)
	}
	text, failure := b.transcriber.Transcribe(audio)
	if err := b.repo.FinishMedia(id, text, failure); err != nil {
		log.Printf("Failed to save transcription: %v", err)
	}

	if failure != nil {
		log.Printf("Failed to transcribe audio: %v", failure)
		msg.Reply("❌ Error: Failed to transcribe audio with Whisper.")
		return
	}
	msg.Reply("📝 *Transcription:*\n\n" + text)
}

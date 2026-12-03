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
	introduction = "Olá! Eu sou o TekstoBot 🤖, um robô que transforma áudio em texto aqui no WhatsApp.\n\n" +
		"Um administrador vai analisar o seu pedido de acesso. Se o administrador autorizar, eu aviso você por aqui."
	accessGranted = "O administrador autorizou o seu acesso ao TekstoBot! 🎉\n\n" +
		"Envie um áudio, e eu respondo com a transcrição (o áudio em texto).\n\n" +
		"Uma inteligência artificial faz a transcrição e às vezes erra."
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
		b.wa.Notify(b.adminPhone, fmt.Sprintf("⚠️ Novo pedido de acesso ao TekstoBot: %s (%s).\n\nAbra o painel para autorizar ou ignorar o pedido.", name, phone))
	}
}

func (b *Bot) transcribe(msg *whatsapp.Message) {
	msg.Reply("⏳ *Estou transcrevendo o áudio...*")

	audio, err := msg.DownloadAudio()
	if err != nil {
		log.Printf("Failed to download audio from %s: %v", msg.Phone(), err)
		msg.Reply("❌ Não consegui baixar o áudio. Envie o áudio de novo.")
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
		msg.Reply("❌ Não consegui transcrever o áudio. Envie o áudio de novo. Se o erro continuar, avise o administrador.")
		return
	}
	msg.Reply("📝 *Transcrição:*\n\n" + result.Text)
}

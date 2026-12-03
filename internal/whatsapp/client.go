// Package whatsapp conecta o bot ao WhatsApp e leva mensagens de um lado ao outro.
package whatsapp

import (
	"context"
	"fmt"
	"log"
	"sync/atomic"

	_ "github.com/lib/pq"
	"go.mau.fi/whatsmeow"
	"go.mau.fi/whatsmeow/proto/waE2E"
	"go.mau.fi/whatsmeow/store/sqlstore"
	"go.mau.fi/whatsmeow/types"
	"go.mau.fi/whatsmeow/types/events"
	waLog "go.mau.fi/whatsmeow/util/log"
)

type Client struct {
	wa   *whatsmeow.Client
	lids *sqlstore.CachedLIDMap
	qr   atomic.Value // string; vazia quando não há pareamento em andamento
}

func NewClient(dsn string) (*Client, error) {
	ctx := context.Background()
	container, err := sqlstore.New(ctx, "postgres", dsn, waLog.Stdout("Database", "WARN", true))
	if err != nil {
		return nil, fmt.Errorf("failed to open session store: %w", err)
	}
	device, err := container.GetFirstDevice(ctx)
	if err != nil {
		return nil, fmt.Errorf("failed to get device: %w", err)
	}
	c := &Client{wa: whatsmeow.NewClient(device, waLog.Stdout("Client", "WARN", true)), lids: container.LIDMap}
	c.qr.Store("")
	return c, nil
}

// Start conecta e passa a entregar as mensagens diretas recebidas a handle.
// Sem sessão salva, inicia o pareamento por QR code.
func (c *Client) Start(handle func(*Message)) error {
	c.wa.AddEventHandler(func(evt any) {
		switch evt := evt.(type) {
		case *events.Message:
			if !evt.Info.IsFromMe && !evt.Info.IsGroup && evt.Info.Chat.Server != types.BroadcastServer {
				handle(&Message{wa: c.wa, evt: evt})
			}
		case *events.LoggedOut:
			log.Println("WhatsApp session was logged out. Restart the bot to pair again.")
		}
	})

	if c.wa.Store.ID == nil {
		codes, err := c.wa.GetQRChannel(context.Background())
		if err != nil {
			return fmt.Errorf("failed to get QR channel: %w", err)
		}
		go c.watchPairing(codes)
	}
	return c.wa.Connect()
}

func (c *Client) watchPairing(codes <-chan whatsmeow.QRChannelItem) {
	for evt := range codes {
		log.Println("Pairing event:", evt.Event)
		// Code só vem preenchido no evento "code": nos demais, o último QR não vale mais.
		c.qr.Store(evt.Code)
	}
}

func (c *Client) Stop() {
	c.wa.Disconnect()
}

func (c *Client) Connected() bool {
	return c.wa.IsConnected() && c.wa.IsLoggedIn()
}

// QR devolve o código de pareamento atual, ou vazio se não houver.
func (c *Client) QR() string {
	return c.qr.Load().(string)
}

// ResetSession esquece a sessão salva. Um novo pareamento exige reiniciar o bot.
func (c *Client) ResetSession() error {
	if c.wa.Store.ID == nil {
		return nil
	}
	ctx := context.Background()
	// Sem conexão o WhatsApp não fica sabendo, mas a sessão local precisa sair mesmo assim.
	if err := c.wa.Logout(ctx); err != nil {
		log.Printf("Failed to log out from WhatsApp, clearing the local session only: %v", err)
		c.wa.Disconnect()
		return c.wa.Store.Delete(ctx)
	}
	return nil
}

// Notify envia uma mensagem em segundo plano, registrando falhas no log.
func (c *Client) Notify(phone, text string) {
	go func() {
		send(c.wa, c.address(phone), &waE2E.Message{Conversation: new(text)})
	}()
}

// address monta o endereço de um contato. O WhatsApp identifica alguns por um
// código (LID) no lugar do telefone, e então é esse código que temos guardado.
func (c *Client) address(phone string) types.JID {
	lid := types.NewJID(phone, types.HiddenUserServer)
	if pn, err := c.lids.GetPNForLID(context.Background(), lid); err == nil && !pn.IsEmpty() {
		return lid
	}
	return types.NewJID(phone, types.DefaultUserServer)
}

func send(wa *whatsmeow.Client, to types.JID, msg *waE2E.Message) {
	if _, err := wa.SendMessage(context.Background(), to, msg); err != nil {
		log.Printf("Failed to send message to %s: %v", to.User, err)
	}
}

// Message é uma mensagem direta recebida.
type Message struct {
	wa  *whatsmeow.Client
	evt *events.Message
}

func (m *Message) Phone() string { return m.evt.Info.Sender.User }
func (m *Message) Name() string  { return m.evt.Info.PushName }

func (m *Message) HasAudio() bool {
	return m.evt.Message.GetAudioMessage() != nil
}

func (m *Message) AudioSeconds() int {
	return int(m.evt.Message.GetAudioMessage().GetSeconds())
}

func (m *Message) DownloadAudio() ([]byte, error) {
	return m.wa.Download(context.Background(), m.evt.Message.GetAudioMessage())
}

// Reply responde citando a mensagem.
func (m *Message) Reply(text string) {
	chat := m.evt.Info.Chat
	send(m.wa, chat, &waE2E.Message{
		ExtendedTextMessage: &waE2E.ExtendedTextMessage{
			Text: new(text),
			ContextInfo: &waE2E.ContextInfo{
				StanzaID:    new(m.evt.Info.ID),
				Participant: new(chat.String()),
			},
		},
	})
}

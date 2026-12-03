package main

import (
	"log"
	"os"
	"os/signal"
	"syscall"

	"tekstobot/internal/ai"
	"tekstobot/internal/auth"
	"tekstobot/internal/bot"
	"tekstobot/internal/config"
	"tekstobot/internal/db"
	"tekstobot/internal/ui"
	"tekstobot/internal/whatsapp"
)

var Version = "dev" // definida no build (Makefile)

func main() {
	cfg, err := config.Load()
	if err != nil {
		log.Fatalf("Invalid configuration: %v", err)
	}

	conn, err := db.Open(cfg.DatabaseDSN)
	if err != nil {
		log.Fatalf("Failed to connect to the database: %v", err)
	}
	defer conn.Close()
	migrationErr := db.Migrate(conn)
	repo := db.NewRepository(conn)

	var transcriber ai.Transcriber
	if cf := cfg.Cloudflare; cf != nil {
		transcriber = ai.NewCloudflareClient(cf.AccountID, cf.APIToken, cf.Language)
	} else {
		transcriber = ai.NewWhisperClient(cfg.WhisperURLs, cfg.WhisperHealthInterval)
	}

	wa, err := whatsapp.NewClient(cfg.DatabaseDSN)
	if err != nil {
		log.Fatalf("Failed to init WhatsApp client: %v", err)
	}
	b := bot.New(repo, wa, transcriber, cfg.AdminPhone)

	server := &ui.Server{Repo: repo, WA: wa, Bot: b, Version: Version}
	if cfg.OIDC != nil {
		if server.Auth, err = auth.New(cfg.OIDC, conn); err != nil {
			log.Fatalf("Failed to initialize OIDC: %v", err)
		}
	}

	if migrationErr != nil {
		log.Printf("MAINTENANCE MODE: the bot is disabled because database migrations failed: %v", migrationErr)
		server.MigrationError = migrationErr.Error()
	} else {
		if err := b.Start(); err != nil {
			log.Fatalf("Failed to start the bot: %v", err)
		}
		defer wa.Stop()
	}

	go func() {
		log.Fatalf("UI server failed: %v", server.Start(cfg.Port))
	}()

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, os.Interrupt, syscall.SIGTERM)
	<-stop
	log.Println("Shutting down...")
}

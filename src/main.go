package main

import (
	"context"
	"errors"
	"github.com/bwmarrin/discordgo"
	"log"
	_ "modernc.org/sqlite"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	_ "time/tzdata"
)

func main() {
	log.SetPrefix("wifi-manage-bot: ")
	cfg, err := loadConfig()
	if err != nil {
		log.Fatal(err)
	}
	db, err := openDB(cfg.dbPath)
	if err != nil {
		log.Fatal(err)
	}
	defer db.Close()

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	authentik := &authentikClient{
		baseURL:          cfg.authentikURL,
		token:            cfg.authentikToken,
		sourceSlug:       cfg.sourceSlug,
		tokenPrefix:      cfg.tokenPrefix,
		tokenDescription: cfg.tokenDescription,
	}

	// Wi-Fi 部員のプロビジョニング。Discord とは独立に動かす
	// (Authentik に届かないあいだは失敗を繰り返して、次の周期で直る)
	var provisionDone chan struct{}
	if cfg.memberGroup != "" {
		provisioner := newProvisioner(cfg, authentik)
		provisionDone = make(chan struct{})
		go func() {
			defer close(provisionDone)
			provisioner.run(ctx)
		}()
		if cfg.webhookToken != "" {
			go func() {
				if err := provisioner.listenAndServe(ctx); err != nil &&
					!errors.Is(err, http.ErrServerClosed) {
					log.Printf("webhook server error: %v", err)
				}
			}()
		}
	}

	dg, err := discordgo.New("Bot " + cfg.botToken)
	if err != nil {
		log.Fatal(err)
	}
	// スラッシュコマンドのみで intents は不要
	dg.Identify.Intents = discordgo.IntentsNone
	b := &bot{
		cfg:       cfg,
		db:        db,
		authentik: authentik,
	}
	dg.AddHandler(b.onReady)
	dg.AddHandler(b.onInteraction)
	if err := dg.Open(); err != nil {
		log.Fatal(err)
	}
	log.Println("started")
	<-ctx.Done()
	log.Println("shutting down")
	dg.Close()
	if provisionDone != nil {
		<-provisionDone
	}
}

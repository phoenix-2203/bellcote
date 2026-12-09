// Command bellcote-relay delivers Bellcote alerts to Telegram and Discord.
//
// It follows the Gno tx-indexer, rebuilds watches and chat links from the
// Bellcote realm's events, and sends notices and watch matches to linked
// chats. Configuration is by environment variable; see README.md.
package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"

	"bellcote/relay/internal/alert"
	"bellcote/relay/internal/discord"
	"bellcote/relay/internal/engine"
	"bellcote/relay/internal/indexer"
	"bellcote/relay/internal/relay"
	"bellcote/relay/internal/state"
	"bellcote/relay/internal/telegram"
)

// Config is read from the environment.
type Config struct {
	BellPkg       string
	TelegramToken string
	DiscordToken  string
	SignURL       string
	TelegramAPI   string
	IndexerHTTP   string
	IndexerWS     string
	GnowebURL     string
	ChainID       string
	RPC           string
	StateFile     string
	StartHeight   int64
	MaxAlertAge   int64
	TxURLFormat   string
}

func loadConfig(getenv func(string) string) (Config, error) {
	get := func(key, def string) string {
		if v := strings.TrimSpace(getenv(key)); v != "" {
			return v
		}
		return def
	}
	c := Config{
		BellPkg:       get("BELLCOTE_PKG", ""),
		TelegramToken: get("TELEGRAM_TOKEN", ""),
		DiscordToken:  get("DISCORD_TOKEN", ""),
		SignURL:       get("SIGN_URL", "https://phoenix-2203.github.io/bellcote/sign/"),
		TelegramAPI:   get("TELEGRAM_API", "https://api.telegram.org"),
		IndexerHTTP:   get("INDEXER_HTTP", "https://indexer.onyx.testnets.gno.land/graphql/query"),
		IndexerWS:     get("INDEXER_WS", "wss://indexer.onyx.testnets.gno.land/graphql/query"),
		GnowebURL:     strings.TrimRight(get("GNOWEB_URL", "https://onyx.testnets.gno.land"), "/"),
		ChainID:       get("CHAIN_ID", "onyx-1"),
		RPC:           get("RPC_URL", "https://rpc.onyx.testnets.gno.land:443"),
		StateFile:     get("STATE_FILE", "bellcote-state.json"),
		TxURLFormat:   get("TX_URL_FORMAT", ""),
	}
	if !strings.HasPrefix(c.BellPkg, "gno.land/r/") {
		return c, fmt.Errorf("BELLCOTE_PKG must be the bell realm path, e.g. gno.land/r/g1.../bell/v0")
	}
	var err error
	if c.StartHeight, err = strconv.ParseInt(get("START_HEIGHT", "0"), 10, 64); err != nil {
		return c, fmt.Errorf("START_HEIGHT: %w", err)
	}
	// About 40 minutes at Onyx's ~4s blocks.
	if c.MaxAlertAge, err = strconv.ParseInt(get("MAX_ALERT_AGE", "600"), 10, 64); err != nil {
		return c, fmt.Errorf("MAX_ALERT_AGE: %w", err)
	}
	return c, nil
}

// consoleSender prints alerts instead of sending them, when no bot token is set.
type consoleSender struct{}

func (consoleSender) Send(target string, m alert.Message) {
	log.Printf("alert to %s:\n%s", target, m.Plain())
}

// router sends each alert to the bot for its target's platform.
type router map[string]engine.Sender

func (r router) Send(target string, m alert.Message) {
	platform, _ := state.SplitTarget(target)
	if s, ok := r[platform]; ok {
		s.Send(target, m)
		return
	}
	log.Printf("no bot configured for %s; dropped an alert", target)
}

func run(ctx context.Context, c Config) error {
	st, err := state.Open(c.StateFile)
	if err != nil {
		return fmt.Errorf("state: %w", err)
	}
	defer func() {
		if err := st.Save(); err != nil {
			log.Printf("state: save: %v", err)
		}
	}()

	realmURL := c.GnowebURL + strings.TrimPrefix(c.BellPkg, "gno.land")
	bots := router{}
	if c.TelegramToken != "" {
		api := telegram.NewClient(c.TelegramToken)
		api.BaseURL = strings.TrimRight(c.TelegramAPI, "/") + "/bot" + c.TelegramToken
		bot := telegram.New(api, telegram.Config{RealmURL: realmURL, PkgPath: c.BellPkg, ChainID: c.ChainID, RPC: c.RPC, SignURL: c.SignURL}, st)
		go bot.Run(ctx)
		bots[state.Telegram] = bot
	}
	if c.DiscordToken != "" {
		bot, err := discord.Run(ctx, c.DiscordToken, discord.Config{RealmURL: realmURL, PkgPath: c.BellPkg, ChainID: c.ChainID, RPC: c.RPC, SignURL: c.SignURL}, st)
		if err != nil {
			return err
		}
		bots[state.Discord] = bot
	}
	var out engine.Sender = bots
	if len(bots) == 0 {
		log.Printf("no bot tokens set: printing alerts to the console")
		out = consoleSender{}
	}

	eng := engine.New(engine.Config{
		BellPkg:     c.BellPkg,
		GnowebURL:   c.GnowebURL,
		TxURLFormat: c.TxURLFormat,
		ChainID:     c.ChainID,
		SignURL:     c.SignURL,
		MaxAlertAge: c.MaxAlertAge,
	}, st, out)

	// Save every few seconds and drop expired link codes.
	go func() {
		t := time.NewTicker(5 * time.Second)
		defer t.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case now := <-t.C:
				st.PruneExpired(now)
				if err := st.Save(); err != nil {
					log.Printf("state: save: %v", err)
				}
			}
		}
	}()

	f := &relay.Follower{
		Src:         indexer.New(c.IndexerHTTP, c.IndexerWS),
		Engine:      eng,
		Store:       st,
		StartHeight: c.StartHeight,
	}
	log.Printf("bellcote relay: following %s via %s", c.BellPkg, c.IndexerWS)
	return f.Run(ctx)
}

func main() {
	c, err := loadConfig(os.Getenv)
	if err != nil {
		log.Fatal(err)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := run(ctx, c); err != nil && err != context.Canceled {
		log.Fatal(err)
	}
}

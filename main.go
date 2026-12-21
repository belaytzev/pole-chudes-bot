package main

import (
	"errors"
	"log/slog"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"
	_ "time/tzdata"

	tele "gopkg.in/telebot.v4"
)

func main() {
	slog.SetDefault(slog.New(slog.NewTextHandler(os.Stderr, nil)))
	if err := run(); err != nil {
		slog.Error("start", "err", err)
		os.Exit(1)
	}
}

func run() error {
	loc, err := time.LoadLocation(env("TZ", "Europe/Moscow"))
	if err != nil {
		return err
	}
	store, err := OpenStore(env("DB_PATH", "bot.db"))
	if err != nil {
		return err
	}
	token := os.Getenv("BOT_TOKEN")
	if token == "" {
		return errors.New("BOT_TOKEN is not set")
	}
	bot, err := tele.NewBot(tele.Settings{
		Token:     token,
		Poller:    &tele.LongPoller{Timeout: 30 * time.Second},
		ParseMode: tele.ModeHTML,
		OnError:   func(err error, c tele.Context) { slog.Error("update error", "err", err) },
	})
	if err != nil {
		return err
	}
	a := &app{bot: bot, store: store, loc: loc, sticker: &spinSticker{id: os.Getenv("SPIN_STICKER")}, pause: framePause}

	var inflight sync.WaitGroup
	bot.Use(func(next tele.HandlerFunc) tele.HandlerFunc {
		return func(c tele.Context) error {
			inflight.Add(1)
			defer inflight.Done()
			return next(c)
		}
	})
	a.routes()

	if err := bot.SetCommands(commands); err != nil {
		slog.Error("set commands", "err", err)
	}
	slog.Info("started", "username", bot.Me.Username)
	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGINT, syscall.SIGTERM)
	go func() { <-stop; bot.Stop() }()
	go a.greetLoop()
	bot.Start()
	inflight.Wait()
	if err := store.Close(); err != nil {
		slog.Error("close store", "err", err)
	}
	return nil
}

func env(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

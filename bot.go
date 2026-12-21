package main

import (
	"html"
	"log/slog"
	"strconv"
	"strings"
	"time"

	tele "gopkg.in/telebot.v4"
)

type app struct {
	bot     *tele.Bot
	store   *Store
	loc     *time.Location
	sticker *spinSticker
	pause   func()
}

var commands = []tele.Command{
	{Text: "igrok", Description: "Записаться в игроки"},
	{Text: "vyhod", Description: "Выйти из игры"},
	{Text: "baraban", Description: "Вращать барабан"},
	{Text: "kapital", Description: "Итоги года"},
	{Text: "zalslavy", Description: "Зал славы"},
	{Text: "moi", Description: "Мой счёт"},
	{Text: "dr", Description: "День рождения"},
	{Text: "citata", Description: "Цитата: сохранить или показать"},
}

func (a *app) routes() {
	a.bot.Use(ignoreThread)
	a.bot.Handle("/start", a.help)
	a.bot.Handle("/help", a.help)
	g := a.bot.Group()
	g.Use(groupOnly)
	g.Handle("/igrok", a.join)
	g.Handle("/vyhod", a.leave)
	g.Handle("/baraban", a.spin)
	g.Handle("/kapital", a.yearTop)
	g.Handle("/zalslavy", a.allTop)
	g.Handle("/moi", a.mine)
	g.Handle("/dr", a.birthday)
	g.Handle("/citata", a.quote)
	g.Handle(tele.OnUserLeft, a.userLeft)
	g.Handle(tele.OnMigration, a.migrate)
}

type threadlessContext struct{ tele.Context }

func (c threadlessContext) Send(what any, opts ...any) error {
	return c.Context.Send(what, append(opts, tele.IgnoreThread)...)
}

// ignoreThread keeps replies next to the draw, which goes to the chat and not to a thread.
// telebot v4 would send them to the thread of the command.
func ignoreThread(next tele.HandlerFunc) tele.HandlerFunc {
	return func(c tele.Context) error { return next(threadlessContext{c}) }
}

func groupOnly(next tele.HandlerFunc) tele.HandlerFunc {
	return func(c tele.Context) error {
		if c.Chat().Type == tele.ChatPrivate {
			return c.Send(pick(PrivateOnly))
		}
		if u := c.Sender(); u != nil && u.IsBot { // anonymous group admins arrive as GroupAnonymousBot
			return nil
		}
		return next(c)
	}
}

// Chats may restrict the allowed reactions, so a failure is only logged.
func (a *app) react(chat *tele.Chat, msg tele.Editable, emoji string) {
	err := a.bot.React(chat, msg, tele.Reactions{Reactions: []tele.Reaction{{Type: "emoji", Emoji: emoji}}, Big: true})
	if err != nil {
		slog.Warn("react", "err", err)
	}
}

func displayName(u *tele.User) string {
	if name := strings.TrimSpace(u.FirstName + " " + u.LastName); name != "" {
		return name
	}
	if u.Username != "" {
		return u.Username
	}
	return strconv.FormatInt(u.ID, 10)
}

func esc(u *tele.User) string { return html.EscapeString(displayName(u)) }

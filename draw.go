package main

import (
	"html"
	"log/slog"
	"math/rand/v2"
	"slices"
	"strconv"
	"time"

	tele "gopkg.in/telebot.v4"
)

func (a *app) spin(c tele.Context) error {
	chat := c.Chat()
	players, err := a.store.Players(chat.ID)
	if err != nil {
		return err
	}
	now := time.Now().In(a.loc)
	excl := a.birthdayExcl(chat.ID, now)
	day := today(now, a.loc)
	user, name, fresh, ok, err := a.store.DrawExcept(chat.ID, day, excl)
	if err != nil {
		return err
	}
	if !ok {
		return c.Send(pick(NotEnough))
	}
	bUser, bName, bOk, err := a.store.Beauty(chat.ID, day, user)
	if err != nil {
		return err
	}
	bName = html.EscapeString(bName)
	name = html.EscapeString(name)
	if !fresh {
		msg := render(pick(Already), "{name}", name)
		if bOk {
			msg += "\n" + render(pick(AlreadyBeauties), "{name}", bName)
		}
		return c.Send(msg)
	}
	days, err := a.store.WinDays(chat.ID, user)
	if err != nil {
		return err
	}
	series := runs(days)
	if len(series) == 0 {
		series = []int{1}
	}
	wins, streak := len(days), series[len(series)-1]
	before := slices.Clone(series)
	before[len(before)-1]--
	a.react(chat, c.Message(), "👀")

	mention := `<a href="tg://user?id=` + strconv.FormatInt(user, 10) + `">` + name + `</a>`
	final := "П🟦🟦🟦Р дня\n\n" + a.deal(chat.ID, "reveals", Reveals) + "\n\n" + render(a.deal(chat.ID, "winners", Winners), "{name}", mention)
	if j, ok := Jubilees[wins]; ok {
		final += "\n\n" + render(pick(j), "{name}", name)
	} else if streak >= 2 {
		final += "\n\n" + render(pick(Streaks), "{name}", name, "{n}", strconv.Itoa(streak))
	}
	final += awardLines(name, stats{Wins: wins - 1, BestStreak: best(before)}, stats{Wins: wins, BestStreak: best(series)})
	final += "\n\n" + a.deal(chat.ID, "prizes", Prizes)
	if bOk {
		bMention := `<a href="tg://user?id=` + strconv.FormatInt(bUser, 10) + `">` + bName + `</a>`
		final += "\n\n" + render(a.deal(chat.ID, "beauties", Beauties), "{name}", bMention)
		bWins, err := a.store.BeautyWins(chat.ID, bUser, "")
		if err != nil {
			return err
		}
		final += awardLines(bName, stats{Beauty: bWins - 1}, stats{Beauty: bWins})
	}
	if len(excl) > 0 && !slices.Contains(excl, user) {
		final += "\n\n" + pick(BirthdayRest)
	}
	frames := []string{
		render(pick(Openings), "{n}", strconv.Itoa(players)),
		pick(Spins),
		pick(Sectors),
		pick(Gifts),
		pick(Letters),
	}

	if sm, err := a.sendSpin(chat); err != nil {
		slog.Error("send sticker", "err", err)
	} else if sm != nil {
		defer func() {
			if err := a.bot.Delete(sm); err != nil {
				slog.Error("delete sticker", "err", err)
			}
		}()
	}
	msg, err := a.bot.Send(chat, frames[0])
	if err != nil {
		return err
	}
	for _, f := range frames[1:] {
		a.pause()
		if _, err := a.bot.Edit(msg, f); err != nil {
			slog.Error("edit frame", "err", err)
		}
	}
	a.pause()
	if _, err := a.bot.Edit(msg, final); err != nil {
		slog.Error("edit final", "err", err)
		return c.Send(final)
	}
	a.react(chat, msg, pick(WinReactions))
	return nil
}

func (a *app) deal(chat int64, name string, pool []string) string {
	p, err := a.store.Deal(chat, name, pool)
	if err != nil {
		slog.Error("deal", "pool", name, "err", err)
		return pick(pool)
	}
	return p
}

func awardLines(name string, before, after stats) string {
	var out string
	for _, aw := range newAwards(before, after) {
		out += "\n\n" + render(pick(AwardNew), "{name}", name, "{award}", aw)
	}
	return out
}

func today(t time.Time, loc *time.Location) string { return t.In(loc).Format("2006-01-02") }

func framePause() { time.Sleep(1500*time.Millisecond + rand.N(time.Second)) }

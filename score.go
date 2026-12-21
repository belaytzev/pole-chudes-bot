package main

import (
	"html"
	"strconv"
	"strings"
	"time"

	tele "gopkg.in/telebot.v4"
)

func (a *app) yearTop(c tele.Context) error {
	now := time.Now().In(a.loc)
	return a.top(c, "🏆 Капитал-шоу "+strconv.Itoa(now.Year()), now.Format("2006")+"-01-01")
}

func (a *app) allTop(c tele.Context) error { return a.top(c, "🏛 Зал славы", "") }

func (a *app) top(c tele.Context, header, since string) error {
	top, err := a.store.Top(c.Chat().ID, since)
	if err != nil {
		return err
	}
	beauty, err := a.store.BeautyTop(c.Chat().ID, since)
	if err != nil {
		return err
	}
	if len(top) == 0 && len(beauty) == 0 {
		return c.Send(pick(EmptyTop))
	}
	return c.Send(topText(header, top, beauty))
}

func topText(header string, top, beauty []Score) string {
	var b strings.Builder
	b.WriteString(header)
	for _, sec := range []struct {
		title string
		top   []Score
	}{{Title, top}, {BeautyTitle, beauty}} {
		if len(sec.top) == 0 {
			continue
		}
		b.WriteString("\n\n" + sec.title + "\n")
		writeTop(&b, sec.top)
	}
	return b.String()
}

func yearEndText(year int, top, beauty []Score) string {
	text := topText(render(pick(YearEnd), "{year}", strconv.Itoa(year)), top, beauty)
	if len(top) == 0 {
		return text
	}
	if len(top) > 1 && top[0].Count == top[1].Count {
		return text + "\n\n" + pick(YearTie)
	}
	return text + "\n\n" + render(pick(YearChampion), "{name}", html.EscapeString(top[0].Name), "{count}", strconv.Itoa(top[0].Count))
}

func writeTop(b *strings.Builder, top []Score) {
	medals := []string{"🥇", "🥈", "🥉"}
	for i, s := range top {
		place := strconv.Itoa(i+1) + "."
		if i < len(medals) {
			place = medals[i]
		}
		b.WriteString("\n" + place + " " + html.EscapeString(s.Name) + " — " + strconv.Itoa(s.Count))
	}
}

func (a *app) mine(c tele.Context) error {
	u := c.Sender()
	year, err := a.store.Wins(c.Chat().ID, u.ID, time.Now().In(a.loc).Format("2006")+"-01-01")
	if err != nil {
		return err
	}
	all, err := a.store.Wins(c.Chat().ID, u.ID, "")
	if err != nil {
		return err
	}
	since := time.Now().In(a.loc).Format("2006") + "-01-01"
	byear, err := a.store.BeautyWins(c.Chat().ID, u.ID, since)
	if err != nil {
		return err
	}
	ball, err := a.store.BeautyWins(c.Chat().ID, u.ID, "")
	if err != nil {
		return err
	}
	days, err := a.store.WinDays(c.Chat().ID, u.ID)
	if err != nil {
		return err
	}
	awards := pick(NoAwards)
	if got := earned(stats{Wins: all, BestStreak: best(runs(days)), Beauty: ball}); len(got) > 0 {
		awards = "🏅 Ачивки: " + strings.Join(got, ", ")
	}
	return c.Send(render(pick(MyScore), "{name}", esc(u), "{year}", strconv.Itoa(year), "{all}", strconv.Itoa(all),
		"{byear}", strconv.Itoa(byear), "{ball}", strconv.Itoa(ball)) + "\n\n" + awards)
}

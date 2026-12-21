package main

import tele "gopkg.in/telebot.v4"

func (a *app) migrate(c tele.Context) error {
	from, to := c.Migration()
	return a.store.Migrate(from, to)
}

func (a *app) help(c tele.Context) error { return c.Send(Help) }

func (a *app) join(c tele.Context) error {
	u := c.Sender()
	fresh, err := a.store.Join(c.Chat().ID, u.ID, displayName(u))
	if err != nil {
		return err
	}
	go a.syncBirthday(u.ID)
	if fresh {
		return c.Send(render(pick(Joined), "{name}", esc(u)))
	}
	return c.Send(render(pick(AlreadyJoined), "{name}", esc(u)))
}

func (a *app) leave(c tele.Context) error {
	u := c.Sender()
	left, err := a.store.Leave(c.Chat().ID, u.ID)
	if err != nil {
		return err
	}
	if left {
		return c.Send(render(pick(LeftGame), "{name}", esc(u)))
	}
	return c.Send(render(pick(NotJoined), "{name}", esc(u)))
}

func (a *app) userLeft(c tele.Context) error {
	u := c.Message().UserLeft
	left, err := a.store.Leave(c.Chat().ID, u.ID)
	if err != nil || !left {
		return err
	}
	return c.Send(render(pick(LeftChat), "{name}", esc(u)))
}

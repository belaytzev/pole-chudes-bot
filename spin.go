package main

import (
	"bytes"
	_ "embed"
	"sync"

	tele "gopkg.in/telebot.v3"
)

//go:embed assets/drum_spin.webm
var drumSpin []byte

const drumSpinName = "drum_spin.webm"

type spinSticker struct {
	mu sync.Mutex
	id string
}

func (s *spinSticker) get() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.id
}

func (s *spinSticker) set(id string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.id = id
}

func (a *app) sendSpin(to tele.Recipient) (*tele.Message, error) {
	if id := a.sticker.get(); id != "" {
		return a.bot.Send(to, &tele.Sticker{File: tele.File{FileID: id}})
	}
	// tele.File keeps the multipart file name unexported and only Document sets it.
	// Telegram needs the .webm name to take the upload as a video sticker.
	doc := &tele.Document{File: tele.FromReader(bytes.NewReader(drumSpin)), FileName: drumSpinName}
	m, err := a.bot.Send(to, &tele.Sticker{File: *doc.MediaFile()})
	if err != nil {
		return nil, err
	}
	if m.Sticker != nil && m.Sticker.FileID != "" {
		a.sticker.set(m.Sticker.FileID)
	}
	return m, nil
}

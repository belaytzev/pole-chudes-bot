package main

import (
	"bytes"
	_ "embed"
	"errors"
	"log"
	"strings"
	"sync"

	tele "gopkg.in/telebot.v3"
)

//go:embed assets/drum_spin.webm
var drumSpin []byte

const drumSpinName = "drum_spin.webm"

type spinSticker struct {
	mu       sync.Mutex
	id       string
	rejected bool
}

// sendSpin returns a nil message and no error after Telegram rejected the embedded file.
func (a *app) sendSpin(to tele.Recipient) (*tele.Message, error) {
	id, m, err := a.spinUpload(to)
	if id == "" || err != nil {
		return m, err
	}
	return a.bot.Send(to, &tele.Sticker{File: tele.File{FileID: id}})
}

// spinUpload returns the known file_id, or uploads the embedded file and returns its message.
// It holds the lock through the upload so that concurrent first draws upload once.
func (a *app) spinUpload(to tele.Recipient) (string, *tele.Message, error) {
	s := a.sticker
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.id != "" || s.rejected {
		return s.id, nil, nil
	}
	// tele.File keeps the multipart file name unexported and Sticker has no FileName,
	// so borrow Document's. Telegram needs the .webm name to take the upload as a video sticker.
	doc := &tele.Document{File: tele.FromReader(bytes.NewReader(drumSpin)), FileName: drumSpinName}
	m, err := a.bot.Send(to, &tele.Sticker{File: *doc.MediaFile()})
	if err != nil {
		if fileRejected(err) {
			s.rejected = true
			log.Printf("embedded spin sticker is off until restart: %v", err)
		}
		return "", nil, err
	}
	if m.Sticker != nil {
		s.id = m.Sticker.FileID
	}
	return "", m, nil
}

// fileRejected tells a Telegram complaint about the uploaded file from one about the chat.
// A false positive turns the sticker off in every chat, so only known file complaints count.
// telebot returns known errors (rights, missing chat, 403) as *tele.Error values and
// unknown ones as plain "telegram: <description> (<code>)" errors.
func fileRejected(err error) bool {
	if errors.Is(err, tele.ErrTooLarge) {
		return true
	}
	var known *tele.Error
	if errors.As(err, &known) {
		return false
	}
	s := err.Error()
	if !strings.HasPrefix(s, "telegram: ") || !strings.HasSuffix(s, "(400)") {
		return false
	}
	low := strings.ToLower(s)
	for _, chat := range []string{"rights", "forbidden", "not allowed"} {
		if strings.Contains(low, chat) {
			return false
		}
	}
	return strings.Contains(s, "STICKER_") || strings.Contains(low, "wrong file type") || strings.Contains(low, "file is too big")
}

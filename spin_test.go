package main

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"

	tele "gopkg.in/telebot.v3"
)

type stickerCall struct {
	fileName string
	body     []byte
	fileID   string
}

func fakeTelegram(t *testing.T) (*tele.Bot, func() []stickerCall) {
	t.Helper()
	var mu sync.Mutex
	var calls []stickerCall
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasSuffix(r.URL.Path, "/sendSticker") {
			http.Error(w, "unexpected "+r.URL.Path, http.StatusNotFound)
			return
		}
		var c stickerCall
		if strings.HasPrefix(r.Header.Get("Content-Type"), "multipart/") {
			f, h, err := r.FormFile("sticker")
			if err != nil {
				t.Errorf("form file: %v", err)
				return
			}
			c.fileName = h.Filename
			c.body, _ = io.ReadAll(f)
		} else {
			var p map[string]string
			if err := json.NewDecoder(r.Body).Decode(&p); err != nil {
				t.Errorf("decode: %v", err)
				return
			}
			c.fileID = p["sticker"]
		}
		mu.Lock()
		calls = append(calls, c)
		mu.Unlock()
		_, _ = io.WriteString(w, `{"ok":true,"result":{"message_id":7,"chat":{"id":1},"sticker":{"file_id":"uploaded-id","file_unique_id":"u"}}}`)
	}))
	t.Cleanup(srv.Close)
	bot, err := tele.NewBot(tele.Settings{URL: srv.URL, Token: "test", Offline: true})
	if err != nil {
		t.Fatal(err)
	}
	return bot, func() []stickerCall {
		mu.Lock()
		defer mu.Unlock()
		return slices.Clone(calls)
	}
}

func TestSendSpinUploadsEmbeddedOnce(t *testing.T) {
	bot, calls := fakeTelegram(t)
	a := &app{bot: bot, sticker: &spinSticker{}}
	chat := &tele.Chat{ID: 1}
	for range 2 {
		if _, err := a.sendSpin(chat); err != nil {
			t.Fatal(err)
		}
	}
	got := calls()
	if len(got) != 2 {
		t.Fatalf("calls = %d, want 2", len(got))
	}
	if got[0].fileName != "drum_spin.webm" {
		t.Errorf("upload file name = %q, want drum_spin.webm", got[0].fileName)
	}
	if !bytes.Equal(got[0].body, drumSpin) || len(drumSpin) == 0 {
		t.Errorf("upload body: %d bytes, embedded %d", len(got[0].body), len(drumSpin))
	}
	if got[1].fileID != "uploaded-id" || got[1].body != nil {
		t.Errorf("second call = %+v, want file_id uploaded-id", got[1])
	}
}

func TestSendSpinUsesEnvSticker(t *testing.T) {
	bot, calls := fakeTelegram(t)
	a := &app{bot: bot, sticker: &spinSticker{id: "env-id"}}
	if _, err := a.sendSpin(&tele.Chat{ID: 1}); err != nil {
		t.Fatal(err)
	}
	got := calls()
	if len(got) != 1 || got[0].fileID != "env-id" || got[0].body != nil {
		t.Errorf("calls = %+v, want one call with file_id env-id", got)
	}
}

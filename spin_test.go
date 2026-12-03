package main

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	tele "gopkg.in/telebot.v3"
)

const okSticker = `{"ok":true,"result":{"message_id":7,"chat":{"id":1},"sticker":{"file_id":"uploaded-id","file_unique_id":"u"}}}`

type stickerCall struct {
	fileName string
	body     []byte
	fileID   string
}

// fakeTelegram answers sendSticker with reply(n), where n counts calls from 0.
func fakeTelegram(t *testing.T, reply func(n int) string) (*tele.Bot, func() []stickerCall) {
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
			time.Sleep(20 * time.Millisecond) // widen the window for concurrent first draws
		} else {
			var p map[string]string
			if err := json.NewDecoder(r.Body).Decode(&p); err != nil {
				t.Errorf("decode: %v", err)
				return
			}
			c.fileID = p["sticker"]
		}
		mu.Lock()
		n := len(calls)
		calls = append(calls, c)
		mu.Unlock()
		_, _ = io.WriteString(w, reply(n))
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

func always(s string) func(int) string { return func(int) string { return s } }

func uploads(calls []stickerCall) int {
	n := 0
	for _, c := range calls {
		if c.body != nil {
			n++
		}
	}
	return n
}

func TestSendSpinUploadsEmbeddedOnce(t *testing.T) {
	bot, calls := fakeTelegram(t, always(okSticker))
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

func TestSendSpinConcurrentFirstDrawsUploadOnce(t *testing.T) {
	bot, calls := fakeTelegram(t, always(okSticker))
	a := &app{bot: bot, sticker: &spinSticker{}}
	var wg sync.WaitGroup
	for i := range 5 {
		wg.Go(func() {
			if _, err := a.sendSpin(&tele.Chat{ID: int64(i + 1)}); err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	if got := calls(); len(got) != 5 || uploads(got) != 1 {
		t.Errorf("calls = %d, uploads = %d, want 5 and 1", len(got), uploads(got))
	}
}

func TestSendSpinStopsAfterFileRejected(t *testing.T) {
	bot, calls := fakeTelegram(t, always(`{"ok":false,"error_code":400,"description":"Bad Request: STICKER_VIDEO_LONG"}`))
	a := &app{bot: bot, sticker: &spinSticker{}}
	chat := &tele.Chat{ID: 1}
	if _, err := a.sendSpin(chat); err == nil {
		t.Fatal("first upload: want error")
	}
	m, err := a.sendSpin(chat)
	if m != nil || err != nil {
		t.Errorf("after rejection = %v, %v, want nil, nil", m, err)
	}
	if got := calls(); len(got) != 1 {
		t.Errorf("calls = %d, want 1", len(got))
	}
}

func TestSendSpinRetriesAfterChatError(t *testing.T) {
	bot, calls := fakeTelegram(t, func(n int) string {
		if n == 0 {
			return `{"ok":false,"error_code":400,"description":"Bad Request: not enough rights to send stickers to the chat"}`
		}
		return okSticker
	})
	a := &app{bot: bot, sticker: &spinSticker{}}
	if _, err := a.sendSpin(&tele.Chat{ID: 1}); err == nil {
		t.Fatal("first upload: want error")
	}
	if _, err := a.sendSpin(&tele.Chat{ID: 2}); err != nil {
		t.Fatal(err)
	}
	if got := calls(); len(got) != 2 || uploads(got) != 2 {
		t.Errorf("calls = %d, uploads = %d, want 2 and 2", len(got), uploads(got))
	}
}

func TestFileRejected(t *testing.T) {
	for _, tc := range []struct {
		desc string
		code int
		want bool
	}{
		{"Bad Request: STICKER_VIDEO_LONG", 400, true},
		{"Bad Request: wrong file type", 400, true},
		{"Request Entity Too Large", 413, true},
		{"Bad Request: file is too big", 400, true},
		{"Bad Request: not enough rights to send stickers to the chat", 400, false},
		{"Bad Request: not enough rights to send stickers and GIFs to the chat", 400, false},
		{"Bad Request: CHAT_SEND_STICKERS_FORBIDDEN", 400, false},
		{"Bad Request: STICKER_SEND_FORBIDDEN", 400, false},
		{"Bad Request: stickers are not allowed in this chat", 400, false},
		{"Bad Request: invalid sticker file", 400, false},
		{"Bad Request: chat not found", 400, false},
		{"Forbidden: bot was kicked from the supergroup chat", 403, false},
		{"Bad Request: TOPIC_CLOSED", 400, false},
		{"Internal Server Error: file storage is down", 500, false},
	} {
		bot, _ := fakeTelegram(t, always(`{"ok":false,"error_code":`+strconv.Itoa(tc.code)+`,"description":"`+tc.desc+`"}`))
		a := &app{bot: bot, sticker: &spinSticker{}}
		_, err := a.sendSpin(&tele.Chat{ID: 1})
		if err == nil {
			t.Fatalf("%s: want error", tc.desc)
		}
		if got := fileRejected(err); got != tc.want {
			t.Errorf("%s: fileRejected(%v) = %v, want %v", tc.desc, err, got, tc.want)
		}
	}
}

func TestSendSpinUsesEnvSticker(t *testing.T) {
	bot, calls := fakeTelegram(t, always(okSticker))
	a := &app{bot: bot, sticker: &spinSticker{id: "env-id"}}
	if _, err := a.sendSpin(&tele.Chat{ID: 1}); err != nil {
		t.Fatal(err)
	}
	got := calls()
	if len(got) != 1 || got[0].fileID != "env-id" || got[0].body != nil {
		t.Errorf("calls = %+v, want one call with file_id env-id", got)
	}
}

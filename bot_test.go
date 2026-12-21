package main

import (
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"

	tele "gopkg.in/telebot.v4"
)

type apiCall struct {
	method string
	params map[string]string
}

type roundTripper func(*http.Request) (*http.Response, error)

func (f roundTripper) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

// recordingBot runs handlers synchronously and records each API call. A missing replies entry means an empty message.
func recordingBot(t *testing.T, replies map[string]string) (*tele.Bot, *[]apiCall) {
	t.Helper()
	calls := &[]apiCall{}
	client := &http.Client{Transport: roundTripper(func(r *http.Request) (*http.Response, error) {
		call := apiCall{method: r.URL.Path[strings.LastIndex(r.URL.Path, "/")+1:]}
		if err := json.NewDecoder(r.Body).Decode(&call.params); err != nil {
			t.Errorf("%s: decode: %v", call.method, err)
		}
		*calls = append(*calls, call)
		body, ok := replies[call.method]
		if !ok {
			body = `{"ok":true,"result":{"message_id":50,"chat":{"id":-1}}}`
		}
		return &http.Response{StatusCode: http.StatusOK, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(body)), Request: r}, nil
	})}
	bot, err := tele.NewBot(tele.Settings{
		Token:       "test",
		Offline:     true,
		Synchronous: true,
		ParseMode:   tele.ModeHTML,
		Client:      client,
		OnError:     func(err error, _ tele.Context) { t.Errorf("handler: %v", err) },
	})
	if err != nil {
		t.Fatal(err)
	}
	return bot, calls
}

func TestRepliesIgnoreThread(t *testing.T) {
	bot, calls := recordingBot(t, nil)
	bot.Use(ignoreThread)
	g := bot.Group()
	g.Use(groupOnly)
	g.Handle("/ping", func(c tele.Context) error { return c.Send("pong") })
	for _, chat := range []*tele.Chat{{ID: -1, Type: tele.ChatSuperGroup}, {ID: 1, Type: tele.ChatPrivate}} {
		*calls = nil
		bot.ProcessUpdate(tele.Update{Message: &tele.Message{ID: 5, ThreadID: 9, Text: "/ping", Chat: chat, Sender: &tele.User{ID: 1}}})
		if len(*calls) != 1 || (*calls)[0].method != "sendMessage" {
			t.Fatalf("%s: calls = %+v, want one sendMessage", chat.Type, *calls)
		}
		if id, ok := (*calls)[0].params["message_thread_id"]; ok {
			t.Errorf("%s: reply went to thread %s", chat.Type, id)
		}
	}
}

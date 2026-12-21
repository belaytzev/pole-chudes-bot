package main

import (
	"encoding/json"
	"io"
	"net/http"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	tele "gopkg.in/telebot.v4"
)

const testChat = -1

type apiCall struct {
	method string
	params map[string]string
}

type telegram struct {
	t       *testing.T
	app     *app
	mu      sync.Mutex
	calls   []apiCall
	replies map[string]string
}

func (tg *telegram) RoundTrip(r *http.Request) (*http.Response, error) {
	call := apiCall{method: r.URL.Path[strings.LastIndex(r.URL.Path, "/")+1:]}
	if err := json.NewDecoder(r.Body).Decode(&call.params); err != nil {
		tg.t.Errorf("%s: decode: %v", call.method, err)
	}
	tg.mu.Lock()
	defer tg.mu.Unlock()
	tg.calls = append(tg.calls, call)
	body, ok := tg.replies[call.method]
	if !ok {
		body = `{"ok":true,"result":{"message_id":50,"chat":{"id":-1}}}`
	}
	return &http.Response{StatusCode: http.StatusOK, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(body)), Request: r}, nil
}

// newTelegram returns an app with the real routes, an empty store and a fake Bot API that records calls.
func newTelegram(t *testing.T) *telegram {
	t.Helper()
	store, err := OpenStore(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	tg := &telegram{t: t, replies: map[string]string{}}
	bot, err := tele.NewBot(tele.Settings{
		Token:       "test",
		Offline:     true,
		Synchronous: true,
		ParseMode:   tele.ModeHTML,
		Client:      &http.Client{Transport: tg},
		OnError:     func(err error, _ tele.Context) { t.Errorf("handler: %v", err) },
	})
	if err != nil {
		t.Fatal(err)
	}
	tg.app = &app{bot: bot, store: store, loc: time.UTC, sticker: &spinSticker{id: "sticker-id"}, pause: func() {}}
	tg.app.routes()
	return tg
}

func (tg *telegram) take() []apiCall {
	tg.mu.Lock()
	defer tg.mu.Unlock()
	calls := tg.calls
	tg.calls = nil
	return calls
}

// message fills in the group chat, the id and a sender unless m sets them, and returns the texts the bot sent.
func (tg *telegram) message(m tele.Message) []string {
	tg.t.Helper()
	if m.ID == 0 {
		m.ID = 5
	}
	if m.Chat == nil {
		m.Chat = &tele.Chat{ID: testChat, Type: tele.ChatSuperGroup}
	}
	if m.Sender == nil {
		m.Sender = &tele.User{ID: 1, FirstName: "Вася"}
	}
	tg.take()
	tg.app.bot.ProcessUpdate(tele.Update{Message: &m})
	var texts []string
	for _, c := range tg.take() {
		if c.method == "sendMessage" {
			if id, ok := c.params["message_thread_id"]; ok {
				tg.t.Errorf("%q went to thread %s", c.params["text"], id)
			}
			texts = append(texts, c.params["text"])
		}
	}
	return texts
}

func (tg *telegram) players(names ...string) {
	tg.t.Helper()
	for i, name := range names {
		if _, err := tg.app.store.Join(testChat, int64(i+1), name); err != nil {
			tg.t.Fatal(err)
		}
	}
}

// from checks that the only text is a phrase of pool rendered with kv.
func from(t *testing.T, got []string, pool []string, kv ...string) {
	t.Helper()
	if len(got) != 1 || !slices.ContainsFunc(pool, func(p string) bool { return render(p, kv...) == got[0] }) {
		t.Errorf("texts = %q, want one phrase of the pool starting with %q", got, pool[0])
	}
}

func TestRepliesIgnoreThread(t *testing.T) {
	tg := newTelegram(t)
	for _, chat := range []*tele.Chat{{ID: testChat, Type: tele.ChatSuperGroup}, {ID: 1, Type: tele.ChatPrivate}} {
		if got := tg.message(tele.Message{ThreadID: 9, Text: "/zalslavy", Chat: chat}); len(got) != 1 {
			t.Errorf("%s: texts = %q, want one", chat.Type, got)
		}
	}
}

func TestGroupOnly(t *testing.T) {
	tg := newTelegram(t)
	private := &tele.Chat{ID: 1, Type: tele.ChatPrivate}
	from(t, tg.message(tele.Message{Text: "/baraban", Chat: private}), PrivateOnly)
	from(t, tg.message(tele.Message{Text: "/help", Chat: private}), []string{Help})
	if got := tg.message(tele.Message{Text: "/igrok", Sender: &tele.User{ID: 9, IsBot: true}}); got != nil {
		t.Errorf("a bot sender got %q", got)
	}
}

func TestJoinAndLeave(t *testing.T) {
	tg := newTelegram(t)
	tg.replies["getChat"] = `{"ok":true,"result":{"id":1,"birthdate":{"day":7,"month":3}}}`
	u := &tele.User{ID: 1, FirstName: "<Вася>"}
	const name = "&lt;Вася&gt;"

	from(t, tg.message(tele.Message{Text: "/igrok", Sender: u}), Joined, "{name}", name)
	from(t, tg.message(tele.Message{Text: "/igrok", Sender: u}), AlreadyJoined, "{name}", name)
	for deadline := time.Now().Add(5 * time.Second); ; time.Sleep(time.Millisecond) {
		if m, d, ok, _ := tg.app.store.GetBirthday(1); ok {
			if m != 3 || d != 7 {
				t.Errorf("profile birthday = %d.%d, want 7.3", d, m)
			}
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("the profile birthday was not saved")
		}
	}
	from(t, tg.message(tele.Message{Text: "/vyhod", Sender: u}), LeftGame, "{name}", name)
	from(t, tg.message(tele.Message{Text: "/vyhod", Sender: u}), NotJoined, "{name}", name)
}

func TestUserLeft(t *testing.T) {
	tg := newTelegram(t)
	tg.players("Вася")
	from(t, tg.message(tele.Message{UserLeft: &tele.User{ID: 1, FirstName: "Вася"}}), LeftChat, "{name}", "Вася")
	if got := tg.message(tele.Message{UserLeft: &tele.User{ID: 1, FirstName: "Вася"}}); got != nil {
		t.Errorf("a member who does not play got %q", got)
	}
}

func TestMigrationMovesPlayers(t *testing.T) {
	tg := newTelegram(t)
	tg.players("Вася", "Петя")
	tg.message(tele.Message{MigrateFrom: testChat, MigrateTo: -1001})
	if n, _ := tg.app.store.Players(-1001); n != 2 {
		t.Errorf("new chat has %d players, want 2", n)
	}
}

func TestSpin(t *testing.T) {
	tg := newTelegram(t)
	from(t, tg.message(tele.Message{Text: "/baraban"}), NotEnough)

	tg.players("<Вася>", "<Вася>", "<Вася>")
	tg.take()
	tg.app.bot.ProcessUpdate(tele.Update{Message: &tele.Message{ID: 5, Text: "/baraban",
		Chat: &tele.Chat{ID: testChat, Type: tele.ChatSuperGroup}, Sender: &tele.User{ID: 1}}})
	calls := tg.take()
	var methods []string
	for _, c := range calls {
		methods = append(methods, c.method)
	}
	want := []string{"setMessageReaction", "sendSticker", "sendMessage", "editMessageText", "editMessageText", "editMessageText",
		"editMessageText", "editMessageText", "setMessageReaction", "deleteMessage"}
	if !slices.Equal(methods, want) {
		t.Fatalf("calls = %v, want %v", methods, want)
	}
	if got := calls[0].params; got["reaction"] != `[{"type":"emoji","emoji":"👀"}]` || got["is_big"] != "true" || got["message_id"] != "5" {
		t.Errorf("first reaction = %v", got)
	}
	final := calls[7].params["text"]
	day := today(time.Now(), time.UTC)
	winner, name, _, _, _ := tg.app.store.Draw(testChat, day)
	beauty, _, _, _ := tg.app.store.Beauty(testChat, day, winner)
	if winner == beauty || !strings.Contains(final, mention(winner, name)) || !strings.Contains(final, mention(beauty, name)) {
		t.Errorf("final must mention the winner %d and the beauty %d: %q", winner, beauty, final)
	}
	if strings.Contains(final, "<Вася>") || strings.ContainsAny(final, "{}") {
		t.Errorf("final has a raw name or an unrendered placeholder: %q", final)
	}
	if !strings.Contains(final, "🎬 Дебютант") || !strings.Contains(final, "🌹 Первый букет") {
		t.Errorf("final has no first awards: %q", final)
	}

	got := tg.message(tele.Message{Text: "/baraban"})
	if len(got) != 1 || strings.Contains(got[0], "tg://user") {
		t.Errorf("second draw of the day = %q, want one text without mentions", got)
	}
}

func TestSpinSendsFinalWhenEditFails(t *testing.T) {
	tg := newTelegram(t)
	tg.players("Вася", "Петя")
	tg.replies["editMessageText"] = `{"ok":false,"error_code":400,"description":"Bad Request: message to edit not found"}`
	got := tg.message(tele.Message{Text: "/baraban"})
	if len(got) != 2 || !strings.Contains(got[1], "tg://user?id=") {
		t.Errorf("texts = %q, want the opening and the final", got)
	}
}

func TestScores(t *testing.T) {
	tg := newTelegram(t)
	from(t, tg.message(tele.Message{Text: "/kapital"}), EmptyTop)

	tg.players("Вася", "Петя")
	thisYear := time.Now().UTC().Format("2006") + "-01-01"
	for _, day := range []string{"2020-05-01", "2020-05-02", thisYear} {
		if _, err := tg.app.store.db.Exec(`INSERT INTO draws (chat_id, day, user_id) VALUES (?, ?, 1)`, testChat, day); err != nil {
			t.Fatal(err)
		}
	}
	for cmd, line := range map[string]string{"/kapital": "🥇 Вася — 1", "/zalslavy": "🥇 Вася — 3"} {
		if got := tg.message(tele.Message{Text: cmd}); len(got) != 1 || !strings.Contains(got[0], line) {
			t.Errorf("%s = %q, want %q", cmd, got, line)
		}
	}
	from(t, tg.message(tele.Message{Text: "/moi"}), withSuffix(MyScore, "\n\n🏅 Ачивки: 🎬 Дебютант, 🎯 Дубль"),
		"{name}", "Вася", "{year}", "1", "{all}", "3", "{byear}", "0", "{ball}", "0")
}

func withSuffix(pool []string, suffix string) []string {
	var out []string
	for _, p := range pool {
		out = append(out, p+suffix)
	}
	return out
}

func TestBirthdayCommand(t *testing.T) {
	tg := newTelegram(t)
	from(t, tg.message(tele.Message{Text: "/dr"}), BirthdayNotFound, "{name}", "Вася")
	from(t, tg.message(tele.Message{Text: "/dr 31.02"}), BirthdayBad)
	from(t, tg.message(tele.Message{Text: "/dr 15.03"}), BirthdaySaved, "{name}", "Вася", "{date}", "15.03")
	from(t, tg.message(tele.Message{Text: "/dr"}), BirthdayKnown, "{name}", "Вася", "{date}", "15.03")
}

func TestQuoteCommand(t *testing.T) {
	tg := newTelegram(t)
	author := &tele.User{ID: 2, FirstName: "Петя"}
	from(t, tg.message(tele.Message{Text: "/citata"}), QuoteEmpty)
	from(t, tg.message(tele.Message{Text: "/citata", ReplyTo: &tele.Message{ID: 3, Sender: author}}), QuoteNoText)
	long := &tele.Message{ID: 3, Sender: author, Text: strings.Repeat("я", quoteMaxLen+1)}
	from(t, tg.message(tele.Message{Text: "/citata", ReplyTo: long}), QuoteTooLong)

	said := &tele.Message{ID: 4, Sender: author, Caption: "a < b", Chat: &tele.Chat{ID: testChat}}
	from(t, tg.message(tele.Message{Text: "/citata", ReplyTo: said}), QuoteSaved)
	from(t, tg.message(tele.Message{Text: "/citata", ReplyTo: said}), QuoteDup)
	from(t, tg.message(tele.Message{Text: "/citata"}), []string{"«a &lt; b»\n— Петя, " + time.Now().UTC().Format("2006")})
}

func TestGreet(t *testing.T) {
	tg := newTelegram(t)
	tg.players("Вася", "Петя")
	if err := tg.app.store.SetBirthday(1, 12, 31, true); err != nil {
		t.Fatal(err)
	}
	if _, _, _, _, err := tg.app.store.Draw(testChat, "2025-12-31"); err != nil {
		t.Fatal(err)
	}
	if _, _, _, _, err := tg.app.store.Draw(testChat, "2026-06-01"); err != nil {
		t.Fatal(err)
	}
	for _, step := range []struct{ hour, want int }{{greetHour - 1, 0}, {greetHour, 2}, {greetHour, 0}, {yearEndHour, 1}, {yearEndHour, 0}} {
		tg.app.greet(time.Date(2026, 12, 31, step.hour, 0, 0, 0, time.UTC))
		if got := tg.take(); len(got) != step.want {
			t.Errorf("%d:00: %d greetings, want %d: %+v", step.hour, len(got), step.want, got)
		}
	}
}

func TestDisplayName(t *testing.T) {
	for want, u := range map[string]*tele.User{
		"Вася Пупкин": {ID: 1, FirstName: "Вася", LastName: "Пупкин", Username: "vasya"},
		"vasya":       {ID: 1, Username: "vasya"},
		"42":          {ID: 42},
	} {
		if got := displayName(u); got != want {
			t.Errorf("displayName(%+v) = %q, want %q", u, got, want)
		}
	}
}

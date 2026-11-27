// Package testkit wires the whole bot on an in-memory store, a fake clock and a fake
// Telegram client so tests can drive real conversations and full days.
package testkit

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"taskbot/internal/app"
	"taskbot/internal/config"
	"taskbot/internal/outbox"
	"taskbot/internal/platform/clock"
	"taskbot/internal/platform/i18n"
	"taskbot/internal/repository/memory"
	"taskbot/internal/scheduler"
	"taskbot/internal/transport/telegram/fsm"
	"taskbot/internal/transport/telegram/handlers"
	"taskbot/internal/transport/telegram/notify"
	"taskbot/internal/transport/telegram/tgapi"
	"taskbot/internal/transport/telegram/views"
)

// Root returns the repository root.
func Root() string {
	_, file, _, _ := runtime.Caller(0)
	return filepath.Join(filepath.Dir(file), "..", "..")
}

// Config loads configs/defaults.yaml with dummy secrets.
func Config(t testing.TB) *config.Config {
	raw, err := os.ReadFile(filepath.Join(Root(), "configs", "defaults.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := config.Parse(raw, false)
	if err != nil {
		t.Fatal(err)
	}
	cfg.Telegram.Token, cfg.Mongo.URI = "test", "mongodb://test"
	cfg.App.LocalePath = filepath.Join(Root(), "locales", "fa.yaml")
	if err := cfg.Validate(); err != nil {
		t.Fatal(err)
	}
	return cfg
}

// Bundle loads the Persian locale.
func Bundle(t testing.TB) *i18n.Bundle {
	b, err := i18n.Load(filepath.Join(Root(), "locales", "fa.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// Msg is one message seen by the fake client.
type Msg struct {
	ID     int
	ChatID int64
	Text   string
	Markup string
	Edited bool
}

// Buttons returns label → callback data of the message's inline keyboard.
func (m Msg) Buttons() map[string]string {
	out := map[string]string{}
	var mk struct {
		Inline [][]struct {
			Text string `json:"text"`
			Data string `json:"callback_data"`
			URL  string `json:"url"`
		} `json:"inline_keyboard"`
	}
	_ = json.Unmarshal([]byte(m.Markup), &mk)
	for _, r := range mk.Inline {
		for _, b := range r {
			if b.Data != "" {
				out[b.Text] = b.Data
			} else {
				out[b.Text] = b.URL
			}
		}
	}
	return out
}

// Fake implements tgapi.Client in memory.
type Fake struct {
	mu       sync.Mutex
	next     int
	Msgs     []Msg // in send order; edits update in place
	Blocked  map[int64]bool
	NotAdmin map[int64]bool
	Answers  []string
	Pins     int
	Copies   int
	Failures int // fail the next N sends with a temporary error
}

// NewFake creates a fake client.
func NewFake() *Fake { return &Fake{Blocked: map[int64]bool{}, NotAdmin: map[int64]bool{}} }

func (f *Fake) Send(_ context.Context, chatID int64, text, markup string) (int, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.Failures > 0 {
		f.Failures--
		return 0, &outbox.APIError{Kind: outbox.KindTemporary, Msg: "network"}
	}
	if f.Blocked[chatID] {
		return 0, &outbox.APIError{Kind: outbox.KindForbidden, Msg: "blocked"}
	}
	f.next++
	f.Msgs = append(f.Msgs, Msg{ID: f.next, ChatID: chatID, Text: text, Markup: markup})
	return f.next, nil
}

func (f *Fake) Edit(_ context.Context, chatID int64, id int, text, markup string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	for i := range f.Msgs {
		if f.Msgs[i].ID == id && f.Msgs[i].ChatID == chatID {
			if f.Msgs[i].Text == text && f.Msgs[i].Markup == markup {
				return &outbox.APIError{Kind: outbox.KindNotModified}
			}
			f.Msgs[i].Text, f.Msgs[i].Markup, f.Msgs[i].Edited = text, markup, true
			return nil
		}
	}
	return &outbox.APIError{Kind: outbox.KindNotFound}
}

func (f *Fake) Pin(context.Context, int64, int) error {
	f.mu.Lock()
	f.Pins++
	f.mu.Unlock()
	return nil
}
func (f *Fake) Answer(_ context.Context, _ string, text string, _ bool) error {
	f.mu.Lock()
	f.Answers = append(f.Answers, text)
	f.mu.Unlock()
	return nil
}
func (f *Fake) IsAdmin(_ context.Context, chatID, _ int64) (bool, error) {
	return !f.NotAdmin[chatID], nil
}
func (f *Fake) Copy(context.Context, int64, int64, int) error {
	f.mu.Lock()
	f.Copies++
	f.mu.Unlock()
	return nil
}
func (f *Fake) Username() string                        { return "testbot" }
func (f *Fake) Run(context.Context, func(tgapi.Update)) {}

// To returns all messages of a chat.
func (f *Fake) To(chatID int64) []Msg {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []Msg
	for _, m := range f.Msgs {
		if m.ChatID == chatID {
			out = append(out, m)
		}
	}
	return out
}

// Last returns the last message of a chat.
func (f *Fake) Last(chatID int64) Msg {
	ms := f.To(chatID)
	if len(ms) == 0 {
		return Msg{}
	}
	return ms[len(ms)-1]
}

// Count returns how many messages contain substr in a chat (0 = any chat).
func (f *Fake) Count(chatID int64, substr string) int {
	f.mu.Lock()
	defer f.mu.Unlock()
	n := 0
	for _, m := range f.Msgs {
		if (chatID == 0 || m.ChatID == chatID) && strings.Contains(m.Text, substr) {
			n++
		}
	}
	return n
}

// Env is a fully wired bot.
type Env struct {
	T      testing.TB
	Cfg    *config.Config
	Clock  *clock.Fake
	Store  *memory.Store
	Client *Fake
	Svc    *app.Services
	H      *handlers.H
	Sched  *scheduler.Scheduler
	Sender *outbox.Sender
	Bundle *i18n.Bundle
	nextUp int64
	msgID  int
}

// New builds an environment starting at the given UTC time.
func New(t testing.TB, start time.Time) *Env {
	cfg := Config(t)
	cfg.Outbox.GlobalPerSec, cfg.Outbox.ChatPerSec, cfg.Outbox.GroupPerMin = 1e6, 1e6, 1e6
	b := Bundle(t)
	clk := clock.NewFake(start)
	st := memory.New()
	fake := NewFake()
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	v := &views.V{T: b, Cfg: cfg, BotName: fake.Username()}
	n := notify.New(st, st, v, clk, cfg)
	svc := app.NewServices(st, clk, cfg, n)
	lim := outbox.NewLimiter(cfg.Outbox.GlobalPerSec, cfg.Outbox.ChatPerSec, cfg.Outbox.GroupPerMin)
	h := handlers.New(handlers.Deps{
		Cfg: cfg, T: b, V: v, Client: fake, Limiter: lim, Store: st,
		FSM: fsm.NewManager(st, clk, cfg.Limits.SessionTTL), Clock: clk, Log: log,
		Onboarding: svc.Onboarding, Members: svc.Members, Settings: svc.Settings, Cycle: svc.Cycle,
		Checkin: svc.Checkin, Leaves: svc.Leaves, Reports: svc.Reports, Backlog: svc.Backlog,
	})
	sender := outbox.NewSender(st, fake, lim, clk, log, app.Hooks(st, svc.Members, log), 1000, cfg.Outbox.MaxAttempts, time.Second, time.Millisecond)
	sched := scheduler.New(st, clk, svc.Runner(), log, 500)
	return &Env{T: t, Cfg: cfg, Clock: clk, Store: st, Client: fake, Svc: svc, H: h, Sched: sched, Sender: sender, Bundle: b}
}

// Tr translates a key (for building expected button labels).
func (e *Env) Tr(key string, kv ...any) string { return e.Bundle.T(key, kv...) }

func (e *Env) update(u tgapi.Update) {
	e.nextUp++
	u.ID = e.nextUp
	if err := e.H.Handle(context.Background(), u); err != nil {
		e.T.Fatalf("handle: %v", err)
	}
	e.Flush()
}

// Text sends a private text message from a user.
func (e *Env) Text(userID int64, text string) {
	e.msgID++
	e.update(tgapi.Update{Kind: tgapi.KindMessage, ChatID: userID, ChatType: "private",
		From: tgapi.User{ID: userID, FirstName: fmt.Sprintf("U%d", userID)}, Text: text, MessageID: e.msgID})
}

// Click presses a button (by exact label) of the newest message in the user's chat that has it.
func (e *Env) Click(userID int64, label string) {
	e.T.Helper()
	ms := e.Client.To(userID)
	for i := len(ms) - 1; i >= 0; i-- {
		if data, ok := ms[i].Buttons()[label]; ok {
			e.ClickData(userID, ms[i].ID, data)
			return
		}
	}
	e.T.Fatalf("button %q not found for user %d; last message: %q", label, userID, e.Client.Last(userID).Text)
}

// ClickData sends a callback with raw data.
func (e *Env) ClickData(userID int64, msgID int, data string) {
	e.update(tgapi.Update{Kind: tgapi.KindCallback, ChatID: userID, ChatType: "private",
		From: tgapi.User{ID: userID, FirstName: fmt.Sprintf("U%d", userID)}, Data: data, CallbackID: "cb", MessageID: msgID})
}

// BotAdded simulates adding the bot to a group by userID.
func (e *Env) BotAdded(userID, chatID int64, title string) {
	e.update(tgapi.Update{Kind: tgapi.KindMembership, ChatID: chatID, ChatType: "supergroup", ChatTitle: title,
		From: tgapi.User{ID: userID, FirstName: fmt.Sprintf("U%d", userID)}, NewStatus: "member", OldStatus: "left"})
}

// Flush drains the outbox completely.
func (e *Env) Flush() {
	for i := 0; i < 100; i++ {
		n, err := e.Sender.Drain(context.Background())
		if err != nil {
			e.T.Fatalf("drain: %v", err)
		}
		if n == 0 {
			return
		}
	}
}

// Tick runs the scheduler once and drains the outbox.
func (e *Env) Tick() {
	if err := e.Sched.Tick(context.Background()); err != nil {
		e.T.Fatalf("tick: %v", err)
	}
	e.Flush()
}

// RunUntil advances the clock minute by minute until t, ticking each minute.
func (e *Env) RunUntil(t time.Time) {
	for e.Clock.Now().Before(t) {
		e.Clock.Advance(time.Minute)
		e.Tick()
	}
}

// Tehran converts a Tehran wall time to UTC.
func Tehran(y int, m time.Month, d, hh, mm int) time.Time {
	loc, _ := time.LoadLocation("Asia/Tehran")
	return time.Date(y, m, d, hh, mm, 0, 0, loc).UTC()
}

// Btn is a button with its label and data.
type Btn struct{ Text, Data string }

// AllButtons returns inline buttons in order.
func (m Msg) AllButtons() []Btn {
	var mk struct {
		Inline [][]struct {
			Text string `json:"text"`
			Data string `json:"callback_data"`
		} `json:"inline_keyboard"`
	}
	_ = json.Unmarshal([]byte(m.Markup), &mk)
	var out []Btn
	for _, r := range mk.Inline {
		for _, b := range r {
			out = append(out, Btn{b.Text, b.Data})
		}
	}
	return out
}

// ClickWhere presses the first button (newest message first) whose data matches.
func (e *Env) ClickWhere(userID int64, match func(b Btn) bool) {
	e.T.Helper()
	ms := e.Client.To(userID)
	for i := len(ms) - 1; i >= 0; i-- {
		for _, b := range ms[i].AllButtons() {
			if match(b) {
				e.ClickData(userID, ms[i].ID, b.Data)
				return
			}
		}
	}
	e.T.Fatalf("no matching button for user %d", userID)
}

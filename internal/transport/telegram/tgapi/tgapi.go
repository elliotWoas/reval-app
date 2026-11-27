// Package tgapi hides the Telegram library behind a small interface. Swapping the library
// or moving to webhooks only touches this package.
package tgapi

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/go-telegram/bot"
	"github.com/go-telegram/bot/models"

	"taskbot/internal/outbox"
)

// User is the sender of an update.
type User struct {
	ID        int64
	FirstName string
	LastName  string
	Username  string
}

// Update is the library-independent view of one incoming update.
type Update struct {
	ID         int64
	Kind       string // message, callback, membership
	ChatID     int64
	ChatType   string // private, group, supergroup, channel
	ChatTitle  string
	From       User
	MessageID  int
	Text       string // text or caption
	CallbackID string
	Data       string
	FileIDs    []string // photo (largest), document or voice file ids
	HasVoice   bool
	MigrateTo  int64
	NewStatus  string // my_chat_member: the bot's new status
	OldStatus  string
}

// Update kinds.
const (
	KindMessage    = "message"
	KindCallback   = "callback"
	KindMembership = "membership"
)

// Private reports whether the update comes from a private chat.
func (u *Update) Private() bool { return u.ChatType == "private" }

// Client is everything the bot needs from Telegram.
type Client interface {
	outbox.API
	Answer(ctx context.Context, callbackID, text string, alert bool) error
	IsAdmin(ctx context.Context, chatID, userID int64) (bool, error)
	Copy(ctx context.Context, toChat, fromChat int64, messageID int) error
	Username() string
	// Run polls updates and calls handle for each, in order, until ctx ends.
	Run(ctx context.Context, handle func(Update))
}

// Bot implements Client with github.com/go-telegram/bot and long polling.
type Bot struct {
	b        *bot.Bot
	username string
	log      *slog.Logger
	handle   func(Update)
}

// New creates the client.
func New(ctx context.Context, token string, pollTimeout, apiTimeout time.Duration, log *slog.Logger) (*Bot, error) {
	tr := http.DefaultTransport.(*http.Transport).Clone()
	hc := &http.Client{Transport: tr, Timeout: pollTimeout + apiTimeout}
	c := &Bot{log: log}
	b, err := bot.New(token,
		bot.WithHTTPClient(pollTimeout+time.Second, hc),
		bot.WithCheckInitTimeout(apiTimeout),
		bot.WithAllowedUpdates(bot.AllowedUpdates{"message", "callback_query", "my_chat_member"}),
		bot.WithNotAsyncHandlers(),
		bot.WithWorkers(1),
		bot.WithDefaultHandler(func(_ context.Context, _ *bot.Bot, upd *models.Update) {
			if c.handle != nil {
				if u, ok := convert(upd); ok {
					c.handle(u)
				}
			}
		}),
		bot.WithErrorsHandler(func(err error) {
			if !errors.Is(err, context.Canceled) {
				log.Warn("telegram", "err", err)
			}
		}),
	)
	if err != nil {
		return nil, fmt.Errorf("telegram init: %w", err)
	}
	me, err := b.GetMe(ctx)
	if err != nil {
		return nil, fmt.Errorf("telegram getMe: %w", err)
	}
	c.b, c.username = b, me.Username
	return c, nil
}

// Username returns the bot username without @.
func (c *Bot) Username() string { return c.username }

// SetMenuWebApp makes the bot's default menu button open the Mini App at url.
func (c *Bot) SetMenuWebApp(ctx context.Context, text, url string) error {
	_, err := c.b.SetChatMenuButton(ctx, &bot.SetChatMenuButtonParams{
		MenuButton: models.MenuButtonWebApp{Type: models.MenuButtonTypeWebApp, Text: text, WebApp: models.WebAppInfo{URL: url}},
	})
	return err
}

// Run starts long polling.
func (c *Bot) Run(ctx context.Context, handle func(Update)) {
	c.handle = handle
	c.b.Start(ctx)
}

func convert(upd *models.Update) (Update, bool) {
	u := Update{ID: upd.ID}
	switch {
	case upd.Message != nil:
		m := upd.Message
		u.Kind = KindMessage
		u.ChatID, u.ChatType, u.ChatTitle = m.Chat.ID, string(m.Chat.Type), m.Chat.Title
		if m.From != nil {
			u.From = User{m.From.ID, m.From.FirstName, m.From.LastName, m.From.Username}
		}
		u.MessageID = m.ID
		u.Text = m.Text
		if u.Text == "" {
			u.Text = m.Caption
		}
		if len(m.Photo) > 0 {
			u.FileIDs = append(u.FileIDs, m.Photo[len(m.Photo)-1].FileID)
		}
		if m.Document != nil {
			u.FileIDs = append(u.FileIDs, m.Document.FileID)
		}
		if m.Voice != nil {
			u.HasVoice = true
		}
		u.MigrateTo = m.MigrateToChatID
	case upd.CallbackQuery != nil:
		q := upd.CallbackQuery
		u.Kind = KindCallback
		u.From = User{q.From.ID, q.From.FirstName, q.From.LastName, q.From.Username}
		u.CallbackID, u.Data = q.ID, q.Data
		if q.Message.Message != nil {
			u.ChatID, u.ChatType = q.Message.Message.Chat.ID, string(q.Message.Message.Chat.Type)
			u.MessageID = q.Message.Message.ID
		} else if q.Message.InaccessibleMessage != nil {
			u.ChatID = q.Message.InaccessibleMessage.Chat.ID
			u.MessageID = q.Message.InaccessibleMessage.MessageID
			u.ChatType = string(q.Message.InaccessibleMessage.Chat.Type)
		}
		if u.ChatID == 0 {
			u.ChatID, u.ChatType = q.From.ID, "private"
		}
	case upd.MyChatMember != nil:
		cm := upd.MyChatMember
		u.Kind = KindMembership
		u.ChatID, u.ChatType, u.ChatTitle = cm.Chat.ID, string(cm.Chat.Type), cm.Chat.Title
		u.From = User{cm.From.ID, cm.From.FirstName, cm.From.LastName, cm.From.Username}
		u.NewStatus, u.OldStatus = string(cm.NewChatMember.Type), string(cm.OldChatMember.Type)
	default:
		return u, false
	}
	return u, true
}

// markup decodes our JSON reply_markup into the library type.
func markup(raw string) (models.ReplyMarkup, error) {
	if raw == "" {
		return nil, nil
	}
	switch {
	case strings.Contains(raw, `"inline_keyboard"`):
		var m models.InlineKeyboardMarkup
		return &m, json.Unmarshal([]byte(raw), &m)
	case strings.Contains(raw, `"remove_keyboard"`):
		var m models.ReplyKeyboardRemove
		return &m, json.Unmarshal([]byte(raw), &m)
	default:
		var m models.ReplyKeyboardMarkup
		return &m, json.Unmarshal([]byte(raw), &m)
	}
}

// Send sends a text message.
func (c *Bot) Send(ctx context.Context, chatID int64, text, rm string) (int, error) {
	mk, err := markup(rm)
	if err != nil {
		return 0, &outbox.APIError{Kind: outbox.KindBadRequest, Msg: err.Error()}
	}
	p := &bot.SendMessageParams{ChatID: chatID, Text: text, LinkPreviewOptions: &models.LinkPreviewOptions{IsDisabled: bot.True()}}
	if mk != nil {
		p.ReplyMarkup = mk
	}
	m, err := c.b.SendMessage(ctx, p)
	if err != nil {
		return 0, classify(err)
	}
	return m.ID, nil
}

// Edit replaces the text (and inline keyboard) of a message.
func (c *Bot) Edit(ctx context.Context, chatID int64, messageID int, text, rm string) error {
	mk, err := markup(rm)
	if err != nil {
		return &outbox.APIError{Kind: outbox.KindBadRequest, Msg: err.Error()}
	}
	p := &bot.EditMessageTextParams{ChatID: chatID, MessageID: messageID, Text: text, LinkPreviewOptions: &models.LinkPreviewOptions{IsDisabled: bot.True()}}
	if _, ok := mk.(*models.InlineKeyboardMarkup); ok {
		p.ReplyMarkup = mk
	}
	_, err = c.b.EditMessageText(ctx, p)
	return classify(err)
}

// Pin pins a message silently.
func (c *Bot) Pin(ctx context.Context, chatID int64, messageID int) error {
	_, err := c.b.PinChatMessage(ctx, &bot.PinChatMessageParams{ChatID: chatID, MessageID: messageID, DisableNotification: true})
	return classify(err)
}

// Answer answers a callback query (removes the loading state of the button).
func (c *Bot) Answer(ctx context.Context, callbackID, text string, alert bool) error {
	_, err := c.b.AnswerCallbackQuery(ctx, &bot.AnswerCallbackQueryParams{CallbackQueryID: callbackID, Text: text, ShowAlert: alert})
	return classify(err)
}

// Copy copies a message (e.g. a proof photo) to another chat.
func (c *Bot) Copy(ctx context.Context, toChat, fromChat int64, messageID int) error {
	_, err := c.b.CopyMessage(ctx, &bot.CopyMessageParams{ChatID: toChat, FromChatID: fromChat, MessageID: messageID})
	return classify(err)
}

// IsAdmin reports whether userID is creator or administrator of chatID.
func (c *Bot) IsAdmin(ctx context.Context, chatID, userID int64) (bool, error) {
	m, err := c.b.GetChatMember(ctx, &bot.GetChatMemberParams{ChatID: chatID, UserID: userID})
	if err != nil {
		return false, classify(err)
	}
	return m.Type == models.ChatMemberTypeOwner || m.Type == models.ChatMemberTypeAdministrator, nil
}

func classify(err error) error {
	if err == nil {
		return nil
	}
	var tm *bot.TooManyRequestsError
	if errors.As(err, &tm) {
		return &outbox.APIError{Kind: outbox.KindRateLimited, RetryAfter: time.Duration(tm.RetryAfter) * time.Second, Msg: tm.Message}
	}
	var me *bot.MigrateError
	if errors.As(err, &me) {
		return &outbox.APIError{Kind: outbox.KindMigrated, MigrateTo: int64(me.MigrateToChatID), Msg: me.Message}
	}
	msg := err.Error()
	switch {
	case errors.Is(err, bot.ErrorForbidden):
		return &outbox.APIError{Kind: outbox.KindForbidden, Msg: msg}
	case errors.Is(err, bot.ErrorBadRequest):
		low := strings.ToLower(msg)
		switch {
		case strings.Contains(low, "message is not modified"):
			return &outbox.APIError{Kind: outbox.KindNotModified, Msg: msg}
		case strings.Contains(low, "message to edit not found"), strings.Contains(low, "message_id_invalid"):
			return &outbox.APIError{Kind: outbox.KindNotFound, Msg: msg}
		case strings.Contains(low, "chat not found"), strings.Contains(low, "bot was kicked"),
			strings.Contains(low, "not enough rights"), strings.Contains(low, "have no rights"),
			strings.Contains(low, "need administrator rights"):
			return &outbox.APIError{Kind: outbox.KindForbidden, Msg: msg}
		}
		return &outbox.APIError{Kind: outbox.KindBadRequest, Msg: msg}
	case errors.Is(err, bot.ErrorNotFound), errors.Is(err, bot.ErrorUnauthorized):
		return &outbox.APIError{Kind: outbox.KindBadRequest, Msg: msg}
	}
	return &outbox.APIError{Kind: outbox.KindTemporary, Msg: msg}
}

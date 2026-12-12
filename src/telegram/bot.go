package telegram

import (
	"context"
	"fmt"
	"strings"
	"time"

	"go.uber.org/zap"
	"gopkg.in/telebot.v4"
	"gopkg.in/telebot.v4/middleware"

	"github.com/ingvarmattis/example/src/log"
)

// Bot methods are no-ops on a nil *Bot, so callers don't check whether Telegram is configured.
type Bot struct {
	tb             *telebot.Bot
	logger         *log.Zap
	allowedChatIDs []int64
}

func New(logger *log.Zap, token string, pollTimeout time.Duration, allowedChatIDs []int64) (*Bot, error) {
	tb, err := telebot.NewBot(telebot.Settings{
		Token:  token,
		Poller: &telebot.LongPoller{Timeout: pollTimeout},
	})
	if err != nil {
		return nil, fmt.Errorf("create telegram bot | %w", err)
	}

	b := &Bot{tb: tb, logger: logger.With(zap.String("component", "telegram")), allowedChatIDs: allowedChatIDs}

	tb.Use(middleware.Whitelist(allowedChatIDs...), b.logRequests)
	tb.Handle("/start", onStart)

	return b, nil
}

func (b *Bot) Run(ctx context.Context) error {
	if b == nil {
		return nil
	}

	b.logger.Info("starting telegram bot")

	go b.tb.Start()
	<-ctx.Done()
	b.tb.Stop()

	return nil
}

// Notify sends an HTML message to every allowed chat.
func (b *Bot) Notify(msg string) {
	if b == nil || msg == "" {
		return
	}

	opts := &telebot.SendOptions{ParseMode: telebot.ModeHTML}
	for _, chatID := range b.allowedChatIDs {
		if _, err := b.tb.Send(&telebot.Chat{ID: chatID}, msg, opts); err != nil {
			b.logger.Error("send message", zap.Error(err), zap.Int64("chat_id", chatID))
		}
	}
}

func (b *Bot) logRequests(next telebot.HandlerFunc) telebot.HandlerFunc {
	return func(c telebot.Context) error {
		start := time.Now()
		err := next(c)

		b.logger.Info("telegram request",
			zap.Int64("chat_id", chatID(c)),
			zap.String("command", command(c.Text())),
			zap.Duration("duration", time.Since(start)),
			zap.Error(err))

		return err
	}
}

func chatID(c telebot.Context) int64 {
	if chat := c.Chat(); chat != nil {
		return chat.ID
	}

	return 0
}

func command(text string) string {
	if !strings.HasPrefix(text, "/") {
		return ""
	}

	cmd, _, _ := strings.Cut(text, " ")

	return cmd
}

func onStart(c telebot.Context) error {
	return c.Send("You have subscribed to updates.")
}

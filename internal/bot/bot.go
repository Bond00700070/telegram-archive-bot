// Package bot provides a thin wrapper around the Telegram Bot API tailored
// to tgsave's needs. The pipeline depends on the Telegram interface (not
// the concrete client) so it can be tested without a real bot.
package bot

import (
	"context"
	"fmt"
	"log"

	tgbotapi "github.com/go-telegram-bot-api/telegram-bot-api/v5"
)

// Telegram is the abstract surface the pipeline uses. Both the real
// *tgbotapi.BotAPI wrapper and test fakes implement it.
type Telegram interface {
	GetFileURL(fileID string) (string, error)
	SendMessage(chatID int64, text string) error
}

// Client wraps tgbotapi.BotAPI.
type Client struct {
	api *tgbotapi.BotAPI
}

// NewClient builds a Bot API client.
func NewClient(token string) (*Client, error) {
	api, err := tgbotapi.NewBotAPI(token)
	if err != nil {
		return nil, fmt.Errorf("telegram: %w", err)
	}
	return &Client{api: api}, nil
}

// Self returns the bot's username for logging.
func (c *Client) Self() string { return c.api.Self.UserName }

// GetFileURL resolves a file_id to a fetchable HTTPS URL.
func (c *Client) GetFileURL(fileID string) (string, error) {
	f, err := c.api.GetFile(tgbotapi.FileConfig{FileID: fileID})
	if err != nil {
		return "", err
	}
	return f.Link(c.api.Token), nil
}

// SendMessage replies in a chat.
func (c *Client) SendMessage(chatID int64, text string) error {
	_, err := c.api.Send(tgbotapi.NewMessage(chatID, text))
	return err
}

// Handler is implemented by the pipeline (avoids an import cycle).
type Handler interface {
	Handle(ctx context.Context, upd tgbotapi.Update)
}

// Run starts long-polling and dispatches updates to handler.
func (c *Client) Run(ctx context.Context, handler Handler, timeoutSec int) error {
	if timeoutSec == 0 {
		timeoutSec = 60
	}
	u := tgbotapi.NewUpdate(0)
	u.Timeout = timeoutSec
	updates := c.api.GetUpdatesChan(u)

	log.Printf("bot @%s started; polling timeout=%ds", c.Self(), timeoutSec)
	for {
		select {
		case <-ctx.Done():
			c.api.StopReceivingUpdates()
			return ctx.Err()
		case upd, ok := <-updates:
			if !ok {
				return nil
			}
			handler.Handle(ctx, upd)
		}
	}
}

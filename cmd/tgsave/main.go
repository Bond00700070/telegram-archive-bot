// tgsave — a Telegram bot that archives forwarded media and external URLs to
// pluggable storage backends (local, S3, WebDAV, rclone) using config-driven
// per-chat / per-kind routing.
//
// Usage:
//
//	tgsave -config /path/to/config.toml
package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"os"
	"os/signal"
	"syscall"

	"github.com/Bond00700070/tgsave/internal/auth"
	"github.com/Bond00700070/tgsave/internal/bot"
	"github.com/Bond00700070/tgsave/internal/config"
	"github.com/Bond00700070/tgsave/internal/downloaders"
	"github.com/Bond00700070/tgsave/internal/pipeline"
	"github.com/Bond00700070/tgsave/internal/router"
	"github.com/Bond00700070/tgsave/internal/storage"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "tgsave:", err)
		os.Exit(1)
	}
}

func run() error {
	cfgPath := flag.String("config", "config.toml", "path to config.toml")
	flag.Parse()

	cfg, err := config.Load(*cfgPath)
	if err != nil {
		return err
	}

	backends, err := storage.BuildAll(cfg.Storage)
	if err != nil {
		return err
	}

	rt := router.New(cfg.Routes)
	al := auth.New(cfg.Bot.AllowedUserIDs)
	dl := downloaders.New(
		cfg.Downloaders.YtdlpPath,
		cfg.Downloaders.Aria2Path,
		cfg.Downloaders.WorkDir,
	)

	tg, err := bot.NewClient(cfg.Bot.Token)
	if err != nil {
		return err
	}

	pipe := pipeline.New(backends, rt, al, dl, tg)

	ctx, cancel := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer cancel()

	log.Printf("tgsave starting; %d backends; %d routes; %d allowed users",
		len(backends), len(cfg.Routes), len(cfg.Bot.AllowedUserIDs))

	if err := tg.Run(ctx, pipe, 60); err != nil && err != context.Canceled {
		return err
	}
	return nil
}

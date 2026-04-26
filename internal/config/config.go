// Package config loads and validates the TOML configuration for tgsave.
package config

import (
	"errors"
	"fmt"
	"os"

	"github.com/BurntSushi/toml"
)

// Config is the top-level configuration loaded from config.toml.
type Config struct {
	Bot         BotConfig          `toml:"bot"`
	Storage     []StorageConfig    `toml:"storage"`
	Routes      []RouteConfig      `toml:"route"`
	Downloaders DownloadersConfig  `toml:"downloaders"`
}

// BotConfig holds Telegram Bot API credentials and the allow-list.
type BotConfig struct {
	Token          string  `toml:"token"`
	AllowedUserIDs []int64 `toml:"allowed_user_ids"`
}

// StorageConfig is a single storage backend definition. The interpretation
// of fields depends on Type. Unused fields for a given Type are ignored.
type StorageConfig struct {
	Name string `toml:"name"`
	Type string `toml:"type"` // local | s3 | webdav | rclone

	// local
	Path string `toml:"path"`

	// s3
	Bucket          string `toml:"bucket"`
	Region          string `toml:"region"`
	Endpoint        string `toml:"endpoint"`
	AccessKeyID     string `toml:"access_key_id"`
	SecretAccessKey string `toml:"secret_access_key"`
	Prefix          string `toml:"prefix"`
	UsePathStyle    bool   `toml:"use_path_style"`

	// webdav
	URL      string `toml:"url"`
	Username string `toml:"username"`
	Password string `toml:"password"`
	// (Path reused)

	// rclone
	Remote string `toml:"remote"`
	// (Path reused)
}

// RouteConfig binds a set of match conditions to a backend name.
//
// MatchKind is one of: "*", "photo", "video", "audio", "voice", "document",
// "animation", "video_note", "youtube", "magnet", "http".
type RouteConfig struct {
	MatchKind string  `toml:"match_kind"`
	MatchChat []int64 `toml:"match_chat"` // empty = any
	MatchHost string  `toml:"match_host"` // empty = any; glob, e.g. "*.youtube.com"
	Backend   string  `toml:"backend"`
}

// DownloadersConfig configures the optional URL downloaders.
type DownloadersConfig struct {
	YtdlpPath string `toml:"ytdlp_path"`
	Aria2Path string `toml:"aria2_path"`
	WorkDir   string `toml:"work_dir"`
}

// Load reads and validates a TOML config from disk.
func Load(path string) (*Config, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read config %q: %w", path, err)
	}
	return Parse(data)
}

// Parse parses+validates a TOML config from bytes.
func Parse(data []byte) (*Config, error) {
	var c Config
	if err := toml.Unmarshal(data, &c); err != nil {
		return nil, fmt.Errorf("parse toml: %w", err)
	}
	if err := c.applyDefaults(); err != nil {
		return nil, err
	}
	if err := c.Validate(); err != nil {
		return nil, err
	}
	return &c, nil
}

func (c *Config) applyDefaults() error {
	if c.Downloaders.YtdlpPath == "" {
		c.Downloaders.YtdlpPath = "yt-dlp"
	}
	if c.Downloaders.Aria2Path == "" {
		c.Downloaders.Aria2Path = "aria2c"
	}
	return nil
}

// validBackendTypes is the set of recognized storage types.
var validBackendTypes = map[string]bool{
	"local":  true,
	"s3":     true,
	"webdav": true,
	"rclone": true,
}

// validKinds is the set of recognized message/URL kinds.
var validKinds = map[string]bool{
	"*":          true,
	"photo":      true,
	"video":      true,
	"audio":      true,
	"voice":      true,
	"document":   true,
	"animation":  true,
	"video_note": true,
	"youtube":    true,
	"magnet":     true,
	"http":       true,
}

// Validate checks the config for internal consistency.
func (c *Config) Validate() error {
	if c.Bot.Token == "" {
		return errors.New("bot.token is required")
	}
	if len(c.Bot.AllowedUserIDs) == 0 {
		return errors.New("bot.allowed_user_ids must contain at least one user id (default-deny)")
	}
	if len(c.Storage) == 0 {
		return errors.New("at least one [[storage]] entry is required")
	}
	seen := map[string]bool{}
	for i, s := range c.Storage {
		if s.Name == "" {
			return fmt.Errorf("storage[%d].name is required", i)
		}
		if seen[s.Name] {
			return fmt.Errorf("storage[%d]: duplicate name %q", i, s.Name)
		}
		seen[s.Name] = true
		if !validBackendTypes[s.Type] {
			return fmt.Errorf("storage %q: unknown type %q (want: local|s3|webdav|rclone)",
				s.Name, s.Type)
		}
		if err := s.validate(); err != nil {
			return fmt.Errorf("storage %q: %w", s.Name, err)
		}
	}
	if len(c.Routes) == 0 {
		return errors.New("at least one [[route]] entry is required")
	}
	for i, r := range c.Routes {
		kind := r.MatchKind
		if kind == "" {
			kind = "*"
			c.Routes[i].MatchKind = kind
		}
		if !validKinds[kind] {
			return fmt.Errorf("route[%d]: unknown match_kind %q", i, kind)
		}
		if r.Backend == "" {
			return fmt.Errorf("route[%d]: backend is required", i)
		}
		if !seen[r.Backend] {
			return fmt.Errorf("route[%d]: backend %q not defined in [[storage]]", i, r.Backend)
		}
	}
	return nil
}

func (s StorageConfig) validate() error {
	switch s.Type {
	case "local":
		if s.Path == "" {
			return errors.New("path is required")
		}
	case "s3":
		if s.Bucket == "" {
			return errors.New("bucket is required")
		}
		if s.Region == "" && s.Endpoint == "" {
			return errors.New("region or endpoint is required")
		}
	case "webdav":
		if s.URL == "" {
			return errors.New("url is required")
		}
	case "rclone":
		if s.Remote == "" {
			return errors.New("remote is required")
		}
	}
	return nil
}

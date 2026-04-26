package config

import (
	"strings"
	"testing"
)

const validTOML = `
[bot]
token = "123:abc"
allowed_user_ids = [12345]

[[storage]]
name = "local"
type = "local"
path = "/data"

[[storage]]
name = "s3-archive"
type = "s3"
bucket = "my-bucket"
region = "us-east-1"

[[route]]
match_kind = "*"
backend = "local"

[[route]]
match_kind = "youtube"
backend = "s3-archive"
`

func TestLoad_Valid(t *testing.T) {
	c, err := Parse([]byte(validTOML))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if c.Bot.Token != "123:abc" {
		t.Fatalf("token mismatch: %q", c.Bot.Token)
	}
	if len(c.Storage) != 2 || len(c.Routes) != 2 {
		t.Fatalf("unexpected counts: %d storage, %d routes", len(c.Storage), len(c.Routes))
	}
	if c.Downloaders.YtdlpPath != "yt-dlp" {
		t.Fatalf("ytdlp default not applied: %q", c.Downloaders.YtdlpPath)
	}
}

func TestValidate_RejectsMissingToken(t *testing.T) {
	missingToken := strings.Replace(validTOML, `token = "123:abc"`, `token = ""`, 1)
	_, err := Parse([]byte(missingToken))
	if err == nil || !strings.Contains(err.Error(), "token") {
		t.Fatalf("expected token error, got %v", err)
	}
}

func TestValidate_RejectsEmptyAllowList(t *testing.T) {
	noAllow := strings.Replace(validTOML, `allowed_user_ids = [12345]`, `allowed_user_ids = []`, 1)
	_, err := Parse([]byte(noAllow))
	if err == nil || !strings.Contains(err.Error(), "allowed_user_ids") {
		t.Fatalf("expected allow-list error, got %v", err)
	}
}

func TestValidate_RejectsUnknownStorageType(t *testing.T) {
	bad := strings.Replace(validTOML, `type = "local"`, `type = "ftp"`, 1)
	_, err := Parse([]byte(bad))
	if err == nil || !strings.Contains(err.Error(), "unknown type") {
		t.Fatalf("expected unknown-type error, got %v", err)
	}
}

func TestValidate_RejectsDuplicateStorageNames(t *testing.T) {
	dup := `
[bot]
token = "x"
allowed_user_ids = [1]

[[storage]]
name = "a"
type = "local"
path = "/x"

[[storage]]
name = "a"
type = "local"
path = "/y"

[[route]]
match_kind = "*"
backend = "a"
`
	_, err := Parse([]byte(dup))
	if err == nil || !strings.Contains(err.Error(), "duplicate") {
		t.Fatalf("expected duplicate-name error, got %v", err)
	}
}

func TestValidate_RejectsRouteToUnknownBackend(t *testing.T) {
	bad := strings.Replace(validTOML, `backend = "s3-archive"`, `backend = "nope"`, 1)
	_, err := Parse([]byte(bad))
	if err == nil || !strings.Contains(err.Error(), "not defined") {
		t.Fatalf("expected unknown-backend error, got %v", err)
	}
}

func TestValidate_RejectsUnknownKind(t *testing.T) {
	bad := strings.Replace(validTOML, `match_kind = "youtube"`, `match_kind = "ftp"`, 1)
	_, err := Parse([]byte(bad))
	if err == nil || !strings.Contains(err.Error(), "match_kind") {
		t.Fatalf("expected unknown-kind error, got %v", err)
	}
}

func TestValidate_RequiresRoute(t *testing.T) {
	noRoutes := `
[bot]
token = "x"
allowed_user_ids = [1]
[[storage]]
name = "a"
type = "local"
path = "/x"
`
	_, err := Parse([]byte(noRoutes))
	if err == nil || !strings.Contains(err.Error(), "[[route]]") {
		t.Fatalf("expected route error, got %v", err)
	}
}

func TestValidate_S3RequiresBucket(t *testing.T) {
	bad := `
[bot]
token = "x"
allowed_user_ids = [1]
[[storage]]
name = "a"
type = "s3"
region = "us-east-1"
[[route]]
match_kind = "*"
backend = "a"
`
	_, err := Parse([]byte(bad))
	if err == nil || !strings.Contains(err.Error(), "bucket") {
		t.Fatalf("expected bucket error, got %v", err)
	}
}

func TestValidate_LocalRequiresPath(t *testing.T) {
	bad := `
[bot]
token = "x"
allowed_user_ids = [1]
[[storage]]
name = "a"
type = "local"
[[route]]
match_kind = "*"
backend = "a"
`
	_, err := Parse([]byte(bad))
	if err == nil || !strings.Contains(err.Error(), "path") {
		t.Fatalf("expected path error, got %v", err)
	}
}

func TestApplyDefaults_KeepsOverrides(t *testing.T) {
	custom := validTOML + `
[downloaders]
ytdlp_path = "/usr/local/bin/yt-dlp"
aria2_path = "/usr/local/bin/aria2c"
work_dir = "/var/tgsave"
`
	c, err := Parse([]byte(custom))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if c.Downloaders.YtdlpPath != "/usr/local/bin/yt-dlp" {
		t.Fatalf("override lost: %q", c.Downloaders.YtdlpPath)
	}
	if c.Downloaders.WorkDir != "/var/tgsave" {
		t.Fatalf("workdir lost: %q", c.Downloaders.WorkDir)
	}
}

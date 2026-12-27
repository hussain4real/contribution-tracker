package githubrelease

import (
	"context"
	"fmt"
	"html"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"

	"go.laravel.com/cache"
	"go.laravel.com/db"
	"go.laravel.com/httpclient"

	"app/models"
)

const CacheKey = "github_releases"

type Release struct {
	ID          int64  `json:"id"`
	Name        string `json:"name"`
	TagName     string `json:"tag_name"`
	Body        string `json:"body"`
	HTMLURL     string `json:"html_url"`
	PublishedAt string `json:"published_at"`
	Prerelease  bool   `json:"prerelease"`
}

type UpdateData struct {
	Latest *Release `json:"latest"`
	Unseen bool     `json:"unseen"`
}

type Config struct {
	Owner              string
	Repo               string
	Token              string
	CacheFreshTTL      time.Duration
	CacheStaleTTL      time.Duration
	IncludePrereleases bool
	Max                int
	IncludeBody        bool
}

func ConfigFromEnv() Config {
	freshSec := envInt("GITHUB_RELEASES_CACHE_FRESH_TTL", 600)
	staleSec := envInt("GITHUB_RELEASES_CACHE_STALE_TTL", 3600)
	maxItems := envInt("GITHUB_RELEASES_MAX", 50)
	if maxItems <= 0 {
		maxItems = 50
	}

	return Config{
		Owner:              strings.TrimSpace(os.Getenv("GITHUB_RELEASES_OWNER")),
		Repo:               strings.TrimSpace(os.Getenv("GITHUB_RELEASES_REPO")),
		Token:              strings.TrimSpace(os.Getenv("GITHUB_RELEASES_TOKEN")),
		CacheFreshTTL:      time.Duration(max(1, freshSec)) * time.Second,
		CacheStaleTTL:      time.Duration(max(1, staleSec)) * time.Second,
		IncludePrereleases: envBool("GITHUB_RELEASES_INCLUDE_PRERELEASES", true),
		Max:                maxItems,
		IncludeBody:        envBool("GITHUB_RELEASES_INCLUDE_BODY", true),
	}
}

type Service struct {
	cfg Config
}

func NewService(cfg ...Config) *Service {
	c := ConfigFromEnv()
	if len(cfg) > 0 {
		c = cfg[0]
		if c.CacheFreshTTL <= 0 {
			c.CacheFreshTTL = 600 * time.Second
		}
		if c.CacheStaleTTL <= 0 {
			c.CacheStaleTTL = 3600 * time.Second
		}
		if c.Max <= 0 {
			c.Max = 50
		}
	}

	return &Service{cfg: c}
}

func (s *Service) Releases(ctx context.Context) ([]Release, error) {
	return cache.Flexible(ctx, CacheKey, s.cfg.CacheFreshTTL, s.cfg.CacheStaleTTL, func(ctx context.Context) ([]Release, error) {
		return s.Fetch(ctx)
	})
}

func (s *Service) Fetch(ctx context.Context) ([]Release, error) {
	if s.cfg.Owner == "" || s.cfg.Repo == "" {
		return []Release{}, nil
	}

	req := httpclient.Header("Accept", "application/vnd.github+json").
		Header("X-GitHub-Api-Version", "2022-11-28").
		ConnectTimeout(2*time.Second).
		Timeout(5*time.Second).
		QueryParam("per_page", strconv.Itoa(s.cfg.Max))
	if s.cfg.Token != "" {
		req = req.Token(s.cfg.Token)
	}

	endpoint := fmt.Sprintf(
		"https://api.github.com/repos/%s/%s/releases",
		url.PathEscape(s.cfg.Owner),
		url.PathEscape(s.cfg.Repo),
	)
	res, err := req.Get(ctx, endpoint)
	if err != nil || res.Status >= 400 {
		return []Release{}, nil
	}

	payload, err := res.JSON[[]map[string]any]()
	if err != nil {
		return []Release{}, nil
	}

	return MapReleasePayload(payload, s.cfg.IncludePrereleases, s.cfg.IncludeBody), nil
}

func (s *Service) Latest(ctx context.Context) (*Release, error) {
	releases, err := s.Releases(ctx)
	if err != nil || len(releases) == 0 {
		return nil, err
	}

	latest := releases[0]
	return &latest, nil
}

func (s *Service) UpdateDataFor(ctx context.Context, user *models.User) (UpdateData, error) {
	latest, err := s.Latest(ctx)
	if err != nil {
		return UpdateData{}, err
	}
	unseen := latest != nil && (user == nil || user.LastSeenChangelogReleaseID == nil || *user.LastSeenChangelogReleaseID != latest.ID)

	return UpdateData{
		Latest: latest,
		Unseen: unseen,
	}, nil
}

func (s *Service) MarkLatestSeen(ctx context.Context, user *models.User) error {
	if user == nil {
		return nil
	}
	latest, err := s.Latest(ctx)
	if err != nil || latest == nil {
		return err
	}

	_, err = db.Table("users").
		WhereEq("id", user.ID).
		Update(ctx, db.Values{"last_seen_changelog_release_id": latest.ID})
	if err == nil {
		id := latest.ID
		user.LastSeenChangelogReleaseID = &id
	}

	return err
}

func MapReleasePayload(payload []map[string]any, includePrereleases, includeBody bool) []Release {
	releases := make([]Release, 0, len(payload))
	for _, item := range payload {
		id, ok := parseID(item["id"])
		tagName, okTag := item["tag_name"].(string)
		htmlURL, okURL := item["html_url"].(string)
		publishedAt, okPub := item["published_at"].(string)
		prerelease, _ := item["prerelease"].(bool)

		if !includePrereleases && prerelease {
			continue
		}
		if !ok || !okTag || !okURL || !okPub {
			continue
		}

		name, _ := item["name"].(string)
		if name == "" {
			name = tagName
		}
		body := ""
		if includeBody {
			if raw, ok := item["body"].(string); ok {
				body = html.EscapeString(raw)
			}
		}

		releases = append(releases, Release{
			ID:          id,
			Name:        name,
			TagName:     tagName,
			Body:        body,
			HTMLURL:     htmlURL,
			PublishedAt: publishedAt,
			Prerelease:  prerelease,
		})
	}

	return releases
}

func parseID(v any) (int64, bool) {
	switch n := v.(type) {
	case float64:
		return int64(n), true
	case int64:
		return n, true
	case int:
		return int64(n), true
	default:
		return 0, false
	}
}

func envInt(key string, fallback int) int {
	raw := strings.TrimSpace(os.Getenv(key))
	if raw == "" {
		return fallback
	}
	v, err := strconv.Atoi(raw)
	if err != nil {
		return fallback
	}

	return v
}

func envBool(key string, fallback bool) bool {
	raw := strings.TrimSpace(os.Getenv(key))
	if raw == "" {
		return fallback
	}
	v, err := strconv.ParseBool(raw)
	if err != nil {
		return fallback
	}

	return v
}

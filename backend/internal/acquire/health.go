// @file health.go
// @description What the health checks and the log's masker need from acquire: each indexer's state (resting, its
// last error, today's calls and grabs against its limits, its last answer) and the indexers' keys in clear, so the
// log can mask them wherever they appear.
// Used by: internal/server (healthchecks.go, the log's secret source).
package acquire

import (
	"time"

	"reel/internal/config"
	"reel/internal/store"
)

// IndexerHealth is an indexer as the Health page sees it.
type IndexerHealth struct {
	ID, Name       string
	Enabled        bool
	RestingUntil   time.Time // zero when not resting
	LastError      string
	APIUsed        int
	APILimit       int // 0: no limit
	GrabsUsed      int
	GrabLimit      int // 0: no limit
	LastAnswer     time.Time
	FailingSinceAt time.Time
}

// IndexerHealth lists every indexer with its state today.
func (s *Service) IndexerHealth() ([]IndexerHealth, error) {
	rows, err := s.indexers(false)
	if err != nil {
		return nil, err
	}
	now := s.now()
	out := make([]IndexerHealth, 0, len(rows))
	for _, r := range rows {
		u := s.usage(r.ID)
		h := IndexerHealth{
			ID: r.ID, Name: r.Name, Enabled: r.Enabled, LastError: r.LastError,
			APIUsed: u.API, APILimit: r.DailyAPILimit, GrabsUsed: u.Grabs, GrabLimit: r.DailyGrabLimit,
			LastAnswer: store.ParseStamp(r.RSSSeenAt), FailingSinceAt: store.ParseStamp(r.FailingSince),
		}
		if until := store.ParseStamp(r.DisabledUntil); until.After(now) {
			h.RestingUntil = until
		}
		out = append(out, h)
	}
	return out, nil
}

// IndexerKeys returns the indexers' keys in clear, for the log's masker only.
func (s *Service) IndexerKeys() []string {
	var sealed []string
	_ = s.App.DB().NewQuery(`SELECT api_key FROM indexers WHERE api_key != ''`).Column(&sealed)
	keys := make([]string, 0, len(sealed))
	for _, k := range sealed {
		if plain, err := config.Secrets.Open(k, s.SecretKey); err == nil && plain != "" {
			keys = append(keys, plain)
		}
	}
	return keys
}

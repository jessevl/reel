// @file stats.go
// @description The numbers behind Settings › Downloads and Settings › Indexers (GET /v1/downloads/stats, admins): per
// day over the last 14 days (UTC days, oldest first, days without any filled with zeros) how many downloads finished
// (imported), how many failed and how many bytes came in, and per indexer its calls and downloads per day (from
// indexer_usage, the same counts its daily limits use).
// Used by: routes.go (Register).
package acquire

import (
	"net/http"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"reel/internal/store"
)

// statsDays is how many days the statistics cover, today included.
const statsDays = 14

// DayCount is one day of finished downloads.
type DayCount struct {
	Day      string `json:"day"`
	Finished int    `json:"finished"`
	Failed   int    `json:"failed"`
	Bytes    int64  `json:"bytes"`
}

// IndexerDay is one day of an indexer's use.
type IndexerDay struct {
	Day   string `json:"day"`
	API   int    `json:"api"`
	Grabs int    `json:"grabs"`
}

// IndexerStats is an indexer's use per day.
type IndexerStats struct {
	ID   string       `json:"id"`
	Name string       `json:"name"`
	Days []IndexerDay `json:"days"`
}

// DownloadStats is the answer of GET /v1/downloads/stats.
type DownloadStats struct {
	Days     []DayCount     `json:"days"`
	Indexers []IndexerStats `json:"indexers"`
}

// statsDaysList is the last statsDays UTC days, oldest first.
func (s *Service) statsDaysList() []string {
	today := s.now()
	out := make([]string, statsDays)
	for i := range out {
		out[i] = today.AddDate(0, 0, i-(statsDays-1)).Format(store.DateLayout)
	}
	return out
}

// Stats counts the finished and failed downloads and each indexer's use per day.
func (s *Service) Stats() (DownloadStats, error) {
	days := s.statsDaysList()
	first := days[0]
	db := s.App.DB()

	var rows []struct {
		Day      string `db:"day"`
		Finished int    `db:"finished"`
		Failed   int    `db:"failed"`
		Bytes    int64  `db:"bytes"`
	}
	err := db.NewQuery(`SELECT substr(finished_at, 1, 10) AS day,
			SUM(CASE WHEN state = 'imported' THEN 1 ELSE 0 END) AS finished,
			SUM(CASE WHEN state = 'failed' THEN 1 ELSE 0 END) AS failed,
			SUM(CASE WHEN state = 'imported' THEN IFNULL(size, 0) ELSE 0 END) AS bytes
		FROM grabs WHERE finished_at >= {:first} AND state IN ('imported', 'failed') GROUP BY day`).
		Bind(dbx.Params{"first": first}).All(&rows)
	if err != nil {
		return DownloadStats{}, err
	}
	byDay := map[string]DayCount{}
	for _, r := range rows {
		byDay[r.Day] = DayCount{Day: r.Day, Finished: r.Finished, Failed: r.Failed, Bytes: r.Bytes}
	}
	out := DownloadStats{Days: make([]DayCount, len(days)), Indexers: []IndexerStats{}}
	for i, d := range days {
		c := byDay[d]
		c.Day = d
		out.Days[i] = c
	}

	indexers, err := s.indexers(false)
	if err != nil {
		return DownloadStats{}, err
	}
	var usage []struct {
		IndexerID string `db:"indexer_id"`
		Day       string `db:"day"`
		API       int    `db:"api"`
		Grabs     int    `db:"grabs"`
	}
	if err := db.NewQuery(`SELECT indexer_id, day, api, grabs FROM indexer_usage WHERE day >= {:first}`).
		Bind(dbx.Params{"first": first}).All(&usage); err != nil {
		return DownloadStats{}, err
	}
	used := map[string]map[string]IndexerDay{}
	for _, u := range usage {
		if used[u.IndexerID] == nil {
			used[u.IndexerID] = map[string]IndexerDay{}
		}
		used[u.IndexerID][u.Day] = IndexerDay{Day: u.Day, API: u.API, Grabs: u.Grabs}
	}
	for _, ix := range indexers {
		st := IndexerStats{ID: ix.ID, Name: ix.Name, Days: make([]IndexerDay, len(days))}
		for i, d := range days {
			u := used[ix.ID][d]
			u.Day = d
			st.Days[i] = u
		}
		out.Indexers = append(out.Indexers, st)
	}
	return out, nil
}

func (s *Service) statsRoute(e *core.RequestEvent) error {
	out, err := s.Stats()
	if err != nil {
		return fail(e, err)
	}
	return e.JSON(http.StatusOK, out)
}

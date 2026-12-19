// @file downloads.go
// @description Following grabs through SABnzbd: progress from the queue, completion and failure from the history, then the import into the library. A completed import removes SABnzbd's history entry and its files (the library holds a hardlink); a failure blocklists the release and searches for the next one.
// Used by: internal/jobs (every 5 s while something downloads, every minute otherwise), routes.go (retry import, keep waiting), the Health stream (StalledGrabs).
//
// SABnzbd may see the shared folder under another path than Reel; sabnzbd.path_from is then replaced by
// sabnzbd.path_to in the storage path it reports.
//
// Rules it holds:
//   - A grab SABnzbd does not list counts as gone only after three reads in a row and ten minutes: a job moving from
//     the queue to the history, or SABnzbd restarting, must not drop it.
//   - A grab's row is written only when something it shows changed (state, progress, size, time left by 30 s or
//     more), not on every 5-second read.
//   - Stalled: the highest progress seen and when it last rose are kept. No new high for 6 hours shows as stalled in
//     Activity; at 24 hours the job is removed from SABnzbd, the release blocklisted ("Stalled for 24 hours.") and the
//     next one searched for. Time waiting in SABnzbd's queue does not count, and 100 % (post-processing) never stalls.
//   - A failure's reason comes from SABnzbd's fail message, or from its stage log when the message is only "Aborted".
//   - An import refused for free space (library.SpaceError) keeps the grab in importing with needs_space set: it
//     shows under Needs you, is tried again on every sync, and goes ahead once there is room.
//
// Adapted from HolyArrs (AGPL-3.0), app/backend/internal/downloads/manager.go (vanish tolerance), poll.go and
// client_choice.go (stall), client_sabnzbd.go (failure reasons from the stage log).
package acquire

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/types"

	"reel/internal/library"
	"reel/internal/logbook"
	"reel/internal/sabnzbd"
	"reel/internal/store"
)

const (
	// vanishMisses and vanishFor: a grab missing from SABnzbd's queue and history is gone only after both.
	vanishMisses = 3
	vanishFor    = 10 * time.Minute
	// StallAfter is how long without a new progress high a download shows as stalled; StallGiveUp when Reel removes
	// it and tries another release.
	StallAfter  = 6 * time.Hour
	StallGiveUp = 24 * time.Hour
	// etaSlack: a change in time left smaller than this is not worth a write.
	etaSlack = 30
	// stalledReason is the blocklist and Activity reason of a download given up after StallGiveUp.
	stalledReason = "Stalled for 24 hours."
)

type grabRow struct {
	ID           string        `db:"id"`
	TitleID      string        `db:"title_id"`
	EpisodeIDs   types.JSONRaw `db:"episode_ids"`
	ReleaseName  string        `db:"release_name"`
	GUID         string        `db:"guid"`
	IndexerID    string        `db:"indexer_id"`
	IndexerName  string        `db:"indexer_name"`
	NzoID        string        `db:"nzo_id"`
	State        string        `db:"state"`
	Storage      string        `db:"storage"`
	Trigger      string        `db:"trigger"`
	GrabbedAt    string        `db:"grabbed_at"`
	Progress     float64       `db:"progress"`
	Size         int64         `db:"size"`
	ETA          int           `db:"eta_seconds"`
	Error        string        `db:"error"`
	Missed       int           `db:"missed"`
	MissedSince  string        `db:"missed_since"`
	ProgressBest float64       `db:"progress_best"`
	ProgressAt   string        `db:"progress_at"`
	NeedsSpace   bool          `db:"needs_space"`
}

func (g grabRow) episodeIDs() []string {
	var ids []string
	store.Decode(g.EpisodeIDs, &ids)
	return ids
}

// Active reports whether any grab is in flight (the job then syncs every few seconds).
func (s *Service) Active() bool {
	var n int
	_ = s.App.DB().NewQuery(`SELECT COUNT(*) FROM grabs WHERE state IN ('queued','downloading','importing')`).Row(&n)
	return n > 0
}

// Sync reads SABnzbd's queue and history and moves grabs along. Imports run here, one after another.
func (s *Service) Sync(ctx context.Context) error {
	if !s.syncMu.TryLock() {
		return nil
	}
	defer s.syncMu.Unlock()
	var grabs []grabRow
	if err := s.App.DB().NewQuery(`SELECT id, title_id, IFNULL(episode_ids, '[]') AS episode_ids, release_name, guid, indexer_id, indexer_name, nzo_id,
		state, storage, trigger, grabbed_at, progress, size, eta_seconds, error, missed, missed_since, progress_best, progress_at, needs_space
		FROM grabs WHERE state IN ('queued','downloading','importing') ORDER BY grabbed_at`).All(&grabs); err != nil {
		return err
	}
	if len(grabs) == 0 {
		return nil
	}
	sab, err := s.Clients.SAB()
	if err != nil {
		return err
	}
	queue, err := sab.Queue(ctx)
	if err != nil {
		return fmt.Errorf("SABnzbd queue: %w", err)
	}
	inQueue := map[string]sabnzbd.QueueSlot{}
	for _, slot := range queue.Slots {
		inQueue[slot.NzoID] = slot
	}
	var lookup []string
	for _, g := range grabs {
		if slot, ok := inQueue[g.NzoID]; ok {
			s.followQueued(ctx, sab, g, slot)
			continue
		}
		if g.State == "importing" && g.Storage != "" {
			continue // already imported or being imported; handled below
		}
		lookup = append(lookup, g.NzoID)
	}
	byID := map[string]sabnzbd.HistorySlot{}
	if len(lookup) > 0 {
		hist, err := sab.HistoryByIDs(ctx, lookup)
		if err != nil {
			return fmt.Errorf("SABnzbd history: %w", err)
		}
		for _, h := range hist {
			byID[h.NzoID] = h
		}
	}
	for _, g := range grabs {
		if _, ok := inQueue[g.NzoID]; ok {
			continue
		}
		h, ok := byID[g.NzoID]
		switch {
		case g.State == "importing" && g.Storage != "":
			s.importGrab(ctx, sab, g, g.Storage)
		case !ok:
			s.missing(g)
		case h.Status == "Completed":
			path := s.mapPath(h.Storage)
			_ = store.Update(s.App.DB(), "grabs", g.ID, dbx.Params{"state": "importing", "progress": 100, "storage": path, "eta_seconds": 0, "missed": 0, "missed_since": ""})
			g.Storage = path
			s.importGrab(ctx, sab, g, path)
		case h.Status == "Failed":
			s.fail(ctx, sab, g, failReason(h), true)
		default:
			// Verifying, Repairing, Extracting, Moving: post-processing.
			cols := changed(g, "downloading", 100, g.Size, 0)
			if g.Missed > 0 {
				cols["missed"], cols["missed_since"] = 0, ""
			}
			if len(cols) > 0 {
				_ = store.Update(s.App.DB(), "grabs", g.ID, cols)
			}
		}
	}
	return nil
}

// changed lists the shown columns that differ from the row; time left counts only when it moved by etaSlack or more.
func changed(g grabRow, state string, progress float64, size int64, eta int) dbx.Params {
	cols := dbx.Params{}
	if state != g.State {
		cols["state"] = state
	}
	if progress != g.Progress {
		cols["progress"] = progress
	}
	if size != g.Size {
		cols["size"] = size
	}
	if d := eta - g.ETA; d >= etaSlack || d <= -etaSlack || (eta == 0) != (g.ETA == 0) {
		cols["eta_seconds"] = eta
	}
	return cols
}

// followQueued updates a grab SABnzbd lists in its queue: state, progress, the stall clock, and gives up on one that
// has made no progress for StallGiveUp.
func (s *Service) followQueued(ctx context.Context, sab *sabnzbd.Client, g grabRow, slot sabnzbd.QueueSlot) {
	state := "downloading"
	if slot.Status == "Queued" || slot.Status == "Paused" || slot.Status == "Grabbing" || slot.Status == "Propagating" {
		state = "queued"
	}
	now := s.now()
	cols := changed(g, state, slot.Percentage, slot.SizeBytes, int(slot.TimeLeft.Seconds()))
	if g.Missed > 0 || g.MissedSince != "" {
		cols["missed"], cols["missed_since"] = 0, ""
	}
	progressAt := store.ParseStamp(g.ProgressAt)
	if state == "downloading" {
		// A new high restarts the clock; so does starting to move after waiting in the queue, which never counts.
		if slot.Percentage > g.ProgressBest || g.State != "downloading" || progressAt.IsZero() {
			cols["progress_best"] = max(slot.Percentage, g.ProgressBest)
			cols["progress_at"] = store.Stamp(now)
			progressAt = now
		}
	}
	if len(cols) > 0 {
		_ = store.Update(s.App.DB(), "grabs", g.ID, cols)
	}
	if state == "downloading" && slot.Percentage < 100 && now.Sub(progressAt) >= StallGiveUp {
		s.giveUpStalled(ctx, sab, g)
	}
}

// missing counts a read in which SABnzbd listed the grab nowhere; after vanishMisses reads and vanishFor it is gone
// (removed in SABnzbd by hand, or lost).
func (s *Service) missing(g grabRow) {
	now := s.now()
	since := store.ParseStamp(g.MissedSince)
	if since.IsZero() {
		since = now
	}
	missed := g.Missed + 1
	if missed >= vanishMisses && now.Sub(since) >= vanishFor {
		_ = store.Update(s.App.DB(), "grabs", g.ID, dbx.Params{"state": "removed", "finished_at": store.Stamp(now), "error": "Removed from SABnzbd.", "missed": missed})
		s.Log.Info("grab gone from SABnzbd", "release", g.ReleaseName, "misses", missed)
		return
	}
	_ = store.Update(s.App.DB(), "grabs", g.ID, dbx.Params{"missed": missed, "missed_since": store.Stamp(since)})
}

// giveUpStalled removes a download that made no progress for StallGiveUp from SABnzbd, blocklists the release and
// searches for another, as "Remove and find another" does.
func (s *Service) giveUpStalled(ctx context.Context, sab *sabnzbd.Client, g grabRow) {
	if err := sab.DeleteQueue(ctx, g.NzoID, true); err != nil {
		s.Log.Warn("could not remove a stalled download from SABnzbd", "release", g.ReleaseName, "error", err)
	}
	s.Log.Info("download stalled; trying another release", "release", g.ReleaseName)
	s.fail(ctx, sab, g, stalledReason, false)
}

func (s *Service) mapPath(p string) string {
	from, to := s.Settings.String("sabnzbd.path_from"), s.Settings.String("sabnzbd.path_to")
	if from != "" && strings.HasPrefix(p, from) {
		return to + strings.TrimPrefix(p, from)
	}
	return p
}

// failMessage turns SABnzbd's failure text into a plain sentence.
func failMessage(m string) string {
	if known := knownFailure(m); known != "" {
		return known
	}
	low := strings.ToLower(m)
	switch {
	case strings.Contains(low, "par2"):
		return "The download could not be repaired."
	case strings.Contains(low, "unpack"):
		return "The download could not be unpacked."
	case strings.TrimSpace(m) == "":
		return "SABnzbd marked the download as failed."
	}
	return trimMessage(cleanLine(m))
}

// knownFailure maps a failure line SABnzbd writes (its fail message or a stage log line) to Reel's sentence, or "".
func knownFailure(m string) string {
	low := strings.ToLower(m)
	has := func(words ...string) bool {
		for _, w := range words {
			if strings.Contains(low, w) {
				return true
			}
		}
		return false
	}
	switch {
	case has("password", "encrypt"):
		return "The download is protected by a password."
	case has("unwanted extension", "forbidden extension"):
		return "The download holds a program or another file type that is not video."
	case has("disk is full", "disk full", "no space left", "write error"):
		return "SABnzbd's disk is full."
	case has("not enough repair blocks", "repair failed"):
		return "The download could not be repaired."
	case has("crc error", "crc failed", "checksum"):
		return "The download is damaged (a checksum failed)."
	case has("not-complete", "cannot be completed", "missing articles", "articles were missing", "not on your server"):
		return "Parts of the download are missing from Usenet."
	case has("unpacking failed", "unpack failed", "failed to unpack", "unpacking error"):
		return "The download could not be unpacked."
	case has("duplicate"):
		return "SABnzbd saw it as a duplicate."
	}
	return ""
}

// genericFailure is a fail message that does not say why: empty, or only "Aborted".
func genericFailure(m string) bool {
	low := strings.ToLower(strings.TrimSpace(m))
	return low == "" || low == "failed" || low == "download failed" || strings.HasPrefix(low, "aborted, cannot be completed")
}

// failureLike reports whether a stage log line reports a problem (SABnzbd also logs what went well).
func failureLike(line string) bool {
	low := strings.ToLower(line)
	for _, w := range []string{"fail", "error", "missing", "abort", "password", "encrypt", "disk full", "disk is full", "short)", "not on your server"} {
		if strings.Contains(low, w) {
			return true
		}
	}
	return false
}

// failReason is the sentence for a failed history job: its fail message, or when that is generic, the latest
// failure line of the download, verify, repair and unpack stages.
func failReason(h sabnzbd.HistorySlot) string {
	if !genericFailure(h.FailMessage) {
		return failMessage(h.FailMessage)
	}
	var fallback string
	for i := len(h.StageLog) - 1; i >= 0; i-- {
		st := h.StageLog[i]
		switch st.Name {
		case "Download", "Verify", "Repair", "Unpack":
		default:
			continue
		}
		for k := len(st.Actions) - 1; k >= 0; k-- {
			for _, line := range strings.Split(breaks.ReplaceAllString(st.Actions[k], "\n"), "\n") {
				line = cleanLine(line)
				if line == "" || !failureLike(line) || genericFailure(line) {
					continue
				}
				if known := knownFailure(line); known != "" {
					return known
				}
				if fallback == "" {
					fallback = trimMessage(line)
				}
			}
		}
	}
	if fallback != "" {
		return fallback
	}
	return failMessage(h.FailMessage)
}

var (
	breaks    = regexp.MustCompile(`(?i)<br\s*/?>`)
	tags      = regexp.MustCompile(`<[^>]+>`)
	links     = regexp.MustCompile(`\s*-?\s*https?://\S+`)
	jobPrefix = regexp.MustCompile(`^\[[^\]]*\]\s*`)
)

// cleanLine drops HTML, links (which may carry keys) and the "[job name]" prefix SABnzbd puts on stage lines.
func cleanLine(l string) string {
	l = breaks.ReplaceAllString(l, " ")
	l = tags.ReplaceAllString(l, "")
	l = links.ReplaceAllString(l, "")
	l = jobPrefix.ReplaceAllString(strings.TrimSpace(l), "")
	return strings.TrimSpace(l)
}

func (s *Service) importGrab(ctx context.Context, sab *sabnzbd.Client, g grabRow, path string) {
	res, err := s.Library.Import(ctx, library.ImportRequest{TitleID: g.TitleID, EpisodeIDs: g.episodeIDs(), Path: path, ReleaseName: g.ReleaseName})
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			// The title was removed while it downloaded.
			_ = store.Update(s.App.DB(), "grabs", g.ID, dbx.Params{"state": "removed", "finished_at": store.Now(), "error": "The title was removed from the library."})
			_ = sab.DeleteHistory(ctx, g.NzoID, true)
			return
		}
		var space *library.SpaceError
		if errors.As(err, &space) {
			// Waiting for room: under Needs you, and tried again on every sync until it fits.
			if msg := space.Error(); !g.NeedsSpace || g.Error != msg {
				if !g.NeedsSpace {
					s.Log.Warn("import waits for free space", "release", g.ReleaseName, "root", space.Root, "left_bytes", space.Left)
				}
				_ = store.Update(s.App.DB(), "grabs", g.ID, dbx.Params{"state": "importing", "needs_space": true, "error": msg})
			}
			return
		}
		msg := "The download could not be imported."
		if len(res.Skipped) > 0 {
			msg = "Not imported: " + strings.Join(res.Skipped, " ")
		}
		if !errors.Is(err, library.ErrNothingToImport) {
			// Something on our side (disk, database): keep it in "importing" and try again next sync.
			logbook.Warn(logbook.Library, fmt.Sprintf("Could not import %s; Reel tries again at the next check.", g.ReleaseName), "error", err)
			if e := trimMessage(err.Error()); e != g.Error || g.NeedsSpace {
				_ = store.Update(s.App.DB(), "grabs", g.ID, dbx.Params{"error": e, "needs_space": false})
			}
			return
		}
		// Nothing could be placed: the files stay in the downloads folder as leftovers (to match by hand), and SABnzbd
		// forgets the job without deleting them.
		s.keepLeftovers(ctx, sab, g, res.Leftovers)
		s.fail(ctx, sab, g, trimMessage(msg), false)
		return
	}
	note := ""
	if len(res.Skipped) > 0 {
		note = strings.Join(res.Skipped, " ")
	}
	hadLeftovers := s.hasLeftovers(g.ID)
	_ = store.Update(s.App.DB(), "grabs", g.ID, dbx.Params{"state": "imported", "finished_at": store.Now(), "error": trimMessage(note), "needs_space": false})
	for _, im := range res.Imported {
		logbook.Info(logbook.Library, fmt.Sprintf("Imported %s into %s.", filepath.Base(im.File.Path), filepath.Dir(im.File.Path)), "release", g.ReleaseName, "replaced", len(im.Replaced))
	}
	if note != "" {
		logbook.Info(logbook.Library, "Some files of "+g.ReleaseName+" were not imported.", "why", note)
	}
	if len(res.Leftovers) > 0 {
		// Some files could not be placed: keep the download's folder for a person to deal with.
		s.keepLeftovers(ctx, sab, g, res.Leftovers)
		return
	}
	if hadLeftovers {
		// A retry placed what was left: the library holds the files now, so the folder can go.
		_ = store.Update(s.App.DB(), "grabs", g.ID, dbx.Params{"leftover": "[]"})
		if err := s.removeInsideComplete(ctx, sab, g.Storage); err != nil {
			s.Log.Debug("could not remove the imported download", "path", g.Storage, "error", err)
		}
	}
	if err := sab.DeleteHistory(ctx, g.NzoID, true); err != nil {
		s.Log.Debug("could not clean SABnzbd history", "nzo", g.NzoID, "error", err)
	}
}

// keepLeftovers records the files of a download that were not placed, and removes SABnzbd's history entry without
// its files.
func (s *Service) keepLeftovers(ctx context.Context, sab *sabnzbd.Client, g grabRow, left []library.Leftover) {
	if len(left) == 0 {
		return
	}
	raw, _ := json.Marshal(left)
	_ = store.Update(s.App.DB(), "grabs", g.ID, dbx.Params{"leftover": string(raw)})
	logbook.Info(logbook.Downloads, fmt.Sprintf("%d file(s) of %s stay in the downloads folder; Activity lists them to match by hand.", len(left), g.ReleaseName))
	if err := sab.DeleteHistory(ctx, g.NzoID, false); err != nil {
		s.Log.Debug("could not clean SABnzbd history", "nzo", g.NzoID, "error", err)
	}
}

// hasLeftovers reports whether a grab has leftover files recorded.
func (s *Service) hasLeftovers(grabID string) bool {
	var raw string
	_ = s.App.DB().NewQuery(`SELECT IFNULL(leftover, '') FROM grabs WHERE id = {:id}`).Bind(dbx.Params{"id": grabID}).Row(&raw)
	raw = strings.TrimSpace(raw)
	return raw != "" && raw != "[]" && raw != "null"
}

// fail marks a grab failed, blocklists the release and starts a search for the next one.
func (s *Service) fail(ctx context.Context, sab *sabnzbd.Client, g grabRow, reason string, deleteFiles bool) {
	_ = store.Update(s.App.DB(), "grabs", g.ID, dbx.Params{"state": "failed", "finished_at": store.Stamp(s.now()), "error": reason})
	s.Blocklist(g.TitleID, g.GUID, g.ReleaseName, g.IndexerName, reason)
	_ = store.Record(s.App.DB(), g.TitleID, g.episodeIDs(), "failed", fmt.Sprintf("%s failed: %s", g.ReleaseName, reason), map[string]any{"release": g.ReleaseName})
	logbook.Warn(logbook.Downloads, fmt.Sprintf("%s failed: %s It is blocklisted; Reel looks for another release.", g.ReleaseName, reason), "indexer", g.IndexerName)
	if deleteFiles {
		_ = sab.DeleteHistory(ctx, g.NzoID, true)
	}
	s.SearchInBackground(g.TitleID, g.episodeIDs(), "retry")
}

// RetryImport tries the import of a failed or stuck grab again (after a person fixed a file or a match, or freed
// space).
func (s *Service) RetryImport(ctx context.Context, grabID string) error {
	var g grabRow
	if err := s.App.DB().Select("*").From("grabs").Where(dbx.HashExp{"id": grabID}).One(&g); err != nil {
		return store.ErrNotFound
	}
	if g.Storage == "" {
		return invalid("this download never finished, so there is nothing to import")
	}
	sab, err := s.Clients.SAB()
	if err != nil {
		return err
	}
	_ = store.Update(s.App.DB(), "grabs", g.ID, dbx.Params{"state": "importing", "error": ""})
	g.State, g.Error = "importing", ""
	s.importGrab(ctx, sab, g, g.Storage)
	return nil
}

// KeepWaiting restarts the stall clock of a download: a person chose to give it another StallGiveUp.
func (s *Service) KeepWaiting(grabID string) error {
	var g grabRow
	if err := s.App.DB().Select("*").From("grabs").Where(dbx.HashExp{"id": grabID}).One(&g); err != nil {
		return store.ErrNotFound
	}
	if g.State != "downloading" && g.State != "queued" {
		return invalid("this download is not in SABnzbd any more")
	}
	return store.Update(s.App.DB(), "grabs", g.ID, dbx.Params{"progress_at": store.Stamp(s.now())})
}

// stalledSince is when a grab's progress last rose, when that was StallAfter or longer ago and it still downloads
// below 100 %; else "".
func stalledSince(state string, progress float64, progressAt string, now time.Time) string {
	at := store.ParseStamp(progressAt)
	if state != "downloading" || progress >= 100 || at.IsZero() || now.Sub(at) < StallAfter {
		return ""
	}
	return progressAt
}

// StalledGrabs lists the downloads with no new progress for StallAfter or longer, longest stalled first, for
// Activity and Health. Each has StalledSince set.
func (s *Service) StalledGrabs() ([]GrabView, error) {
	cut := store.Stamp(s.now().Add(-StallAfter))
	views := s.grabViews(`g.state = 'downloading' AND g.progress < 100 AND g.progress_at != '' AND g.progress_at <= {:cut} ORDER BY g.progress_at`,
		dbx.Params{"cut": cut}, 200)
	return views, nil
}

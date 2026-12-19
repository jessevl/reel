// @file handimport_store.go
// @description Import files keeps its finished scans and adoptions in the database (collection hand_jobs, JSON per
// job, the last handKeep), so after a restart the folder view still shows the last scan and the last adoption. What
// an adoption imported is marked "already here" in the stored scans, so adopted stays adopted. When a stored scan is
// read again, files that are gone from disk are dropped and the counts recomputed; a scan with nothing left is not
// shown. A scan or adoption still running when Reel stops is not kept: it was never finished.
// Used by: handimport.go (StartHandScan, HandJob), handimport_adopt.go (StartAdopt), handimport_routes.go (the last route).
package library

import (
	"encoding/json"
	"os"
	"sort"

	"ganigeorgiev.com/pocketbase/dbx"

	"reel/internal/store"
)

type handRow struct {
	JobID    string `db:"job_id"`
	Kind     string `db:"kind"`
	Finished string `db:"finished"`
	Data     string `db:"data"`
}

// handSave keeps a finished job, replacing a row with the same id, and forgets all but the newest handKeep.
func (s *Service) handSave(j HandJob) {
	_, err := s.App.DB().NewQuery(`INSERT INTO hand_jobs (id, job_id, kind, path, started, finished, data)
		VALUES ({:id}, {:job}, {:kind}, {:path}, {:started}, {:finished}, {:data})
		ON CONFLICT(job_id) DO UPDATE SET path = excluded.path, started = excluded.started, finished = excluded.finished, data = excluded.data`).
		Bind(dbx.Params{"id": store.NewID(), "job": j.ID, "kind": j.Kind, "path": j.Path, "started": j.Started, "finished": j.Finished, "data": store.JSON(j)}).Execute()
	if err != nil {
		s.Log.Warn("import files: could not keep the job", "job", j.ID, "error", err)
		return
	}
	_, _ = s.App.DB().NewQuery(`DELETE FROM hand_jobs WHERE id NOT IN (SELECT id FROM hand_jobs ORDER BY finished DESC, id DESC LIMIT {:n})`).
		Bind(dbx.Params{"n": handKeep}).Execute()
}

func decodeHand(row handRow) (HandJob, bool) {
	var j HandJob
	if err := json.Unmarshal([]byte(row.Data), &j); err != nil || j.ID == "" {
		return HandJob{}, false
	}
	return j, true
}

// handDrop removes the files of a stored scan that are gone from disk and recounts. It reports whether the scan
// still has anything to show (a scan that never had files is shown as it was).
func handDrop(j *HandJob) bool {
	if j.Kind != "scan" {
		return true
	}
	had := len(j.Items)
	kept := make([]HandItem, 0, had)
	for _, it := range j.Items {
		if _, err := os.Stat(it.Path); err == nil {
			kept = append(kept, it)
		}
	}
	j.Items = kept
	j.Videos = len(kept)
	j.Counts = map[string]int{}
	for _, it := range kept {
		j.Counts[it.Status]++
	}
	return had == 0 || len(kept) > 0
}

// handLoad reads a stored job by id (a scan with stale files dropped).
func (s *Service) handLoad(id string) (HandJob, bool) {
	var row handRow
	if err := s.App.DB().Select("job_id", "kind", "finished", "data").From("hand_jobs").Where(dbx.HashExp{"job_id": id}).One(&row); err != nil {
		return HandJob{}, false
	}
	j, ok := decodeHand(row)
	if !ok || !handDrop(&j) {
		return HandJob{}, false
	}
	return j, true
}

// HandLast is what the folder view shows when it opens: the latest scan, and the last adoption if it came after that
// scan (a new look starts afresh). A job still running comes first.
func (s *Service) HandLast() (scan, adopt *HandJob) {
	if j := s.hand.running("scan"); j != nil {
		out, _ := s.hand.get(j.ID)
		scan = &out
	}
	if j := s.hand.running("adopt"); j != nil {
		out, _ := s.hand.get(j.ID)
		adopt = &out
	}
	var rows []handRow
	_ = s.App.DB().Select("job_id", "kind", "finished", "data").From("hand_jobs").OrderBy("finished DESC", "id DESC").All(&rows)
	for _, row := range rows {
		if scan != nil && adopt != nil {
			break
		}
		j, ok := decodeHand(row)
		if !ok {
			continue
		}
		switch {
		case j.Kind == "scan" && scan == nil:
			if handDrop(&j) {
				scan = &j
			}
		case j.Kind == "adopt" && adopt == nil:
			adopt = &j
		}
	}
	if scan != nil && adopt != nil && adopt.Started < scan.Started {
		adopt = nil
	}
	return scan, adopt
}

// handMarkAdopted marks what an adoption imported as already here in the stored scans and in those in memory.
func (s *Service) handMarkAdopted(results []AdoptResult) {
	done := map[string]AdoptResult{}
	for _, r := range results {
		if r.Status == "imported" {
			done[r.Path] = r
		}
	}
	if len(done) == 0 {
		return
	}
	mark := func(j *HandJob) bool {
		changed := false
		for i := range j.Items {
			r, ok := done[j.Items[i].Path]
			if !ok || j.Items[i].Status == HandHere {
				continue
			}
			it := &j.Items[i]
			it.Status, it.Why = HandHere, "Adopted into the library."
			it.Existing = &HandExisting{Path: r.Dest, Quality: it.Quality}
			changed = true
		}
		if changed {
			j.Counts = map[string]int{}
			for _, it := range j.Items {
				j.Counts[it.Status]++
			}
		}
		return changed
	}
	var rows []handRow
	_ = s.App.DB().Select("job_id", "kind", "finished", "data").From("hand_jobs").Where(dbx.HashExp{"kind": "scan"}).All(&rows)
	sort.Slice(rows, func(a, b int) bool { return rows[a].Finished > rows[b].Finished })
	for _, row := range rows {
		if j, ok := decodeHand(row); ok && mark(&j) {
			s.handSave(j)
		}
	}
	s.hand.mu.Lock()
	for _, j := range s.hand.jobs {
		if j.Kind == "scan" && !j.Running {
			mark(j)
		}
	}
	s.hand.mu.Unlock()
}

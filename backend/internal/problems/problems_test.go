// @file problems_test.go
// @description Tests the problems: what a report checks, the states (open, replacing, fixed, reopened), the release
// turned down with a sentence, the close when the importer replaces the file, the 30 days of Fixed lately, and the
// facts sentence about audio languages.
package problems

import (
	"errors"
	"strings"
	"testing"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"

	"reel/internal/decide"
	"reel/internal/probe"
	"reel/internal/store"
	"reel/internal/testutil"
)

type blocked struct{ title, guid, name, indexer, reason string }

type fakeFinder struct {
	prints   []decide.Fingerprint
	blocked  []blocked
	searched [][]string
}

func (f *fakeFinder) Blocklist(titleID, guid, name, indexer, reason string) {
	f.blocked = append(f.blocked, blocked{titleID, guid, name, indexer, reason})
}

func (f *fakeFinder) BlocklistFingerprint(titleID, name, reason string, fp decide.Fingerprint) {
	f.prints = append(f.prints, fp)
}

func (f *fakeFinder) SearchInBackground(titleID string, episodeIDs []string, trigger string) bool {
	f.searched = append(f.searched, episodeIDs)
	return true
}

type fixture struct {
	svc    *Service
	finder *fakeFinder
	series string
	ep1    string
	ep2    string
	file1  string
	film   string
	filmF  string
	user   string
}

func audioInfo(langs ...string) string {
	info := probe.Info{Container: "mkv"}
	for i, l := range langs {
		info.Audio = append(info.Audio, probe.Audio{Index: i, Codec: "eac3", Language: l})
	}
	return store.JSON(info)
}

func setup(t *testing.T) *fixture {
	t.Helper()
	app := testutil.NewApp(t)
	db := app.DB()
	user := testutil.CreateUser(t, app, "nina@example.com", "a-long-password")
	user.Set("name", "Nina")
	if err := app.Save(user); err != nil {
		t.Fatal(err)
	}
	f := &fixture{finder: &fakeFinder{}, user: user.Id}
	f.svc = New(app, f.finder)
	ins := func(table string, cols dbx.Params) string {
		t.Helper()
		id, err := store.Insert(db, table, cols)
		if err != nil {
			t.Fatal(err)
		}
		return id
	}
	f.series = ins("titles", dbx.Params{"kind": "series", "tmdb_id": 1, "title": "Severance", "original_language": "en", "match": "matched"})
	f.file1 = ins("files", dbx.Params{"title_id": f.series, "path": "/tv/Severance/S02E07.mkv", "release_name": "Severance.S02E07.1080p.WEB-DL.DDP5.1.H.265-NOGRP",
		"media_info": audioInfo("ita"), "subtitles": "[]"})
	f.ep1 = ins("episodes", dbx.Params{"title_id": f.series, "season": 2, "number": 7, "name": "Chikhai Bardo", "file_id": f.file1})
	f.ep2 = ins("episodes", dbx.Params{"title_id": f.series, "season": 2, "number": 8, "name": "Sweet Vitriol", "file_id": ""})
	ins("grabs", dbx.Params{"title_id": f.series, "release_name": "Severance.S02E07.1080p.WEB-DL.DDP5.1.H.265-NOGRP", "guid": "guid-7",
		"indexer_name": "Stub", "state": "imported", "episode_ids": `["` + f.ep1 + `"]`, "grabbed_at": "2026-11-01 10:00:00"})
	f.film = ins("titles", dbx.Params{"kind": "film", "tmdb_id": 2, "title": "Dune: Part Two", "original_language": "en", "match": "matched"})
	f.filmF = ins("files", dbx.Params{"title_id": f.film, "path": "/movies/Dune.mkv", "release_name": "Dune.Part.Two.2024.1080p.WEB-DL-GRP",
		"media_info": audioInfo("eng"), "subtitles": "[]", "added_at": "2026-11-01 10:00:00"})
	return f
}

func TestAReportChecksWhatItIsAbout(t *testing.T) {
	f := setup(t)
	cases := []struct {
		in   Input
		want string
	}{
		{Input{TitleID: f.series, EpisodeID: f.ep1, Kind: "smell"}, "kind must be"},
		{Input{TitleID: f.series, EpisodeID: f.ep1, Kind: "sound", Detail: "blocky"}, "not a detail of sound"},
		{Input{TitleID: f.series, EpisodeID: f.ep1, Kind: "other", Note: strings.Repeat("ü", 501)}, "at most 500"},
		{Input{TitleID: f.series, Kind: "picture"}, "choose the episode"},
		{Input{TitleID: f.series, EpisodeID: f.ep2, Kind: "picture"}, "no file to report"},
		{Input{TitleID: f.film, EpisodeID: f.ep1, FileID: f.file1, Kind: "picture"}, "not in the library"},
		{Input{TitleID: f.series, EpisodeID: f.ep1, Kind: "picture", Source: "phone"}, "source must be"},
		{Input{TitleID: f.series, EpisodeID: f.ep1, Kind: "picture", Context: []byte(`[1,2]`)}, "JSON object"},
	}
	for _, c := range cases {
		_, err := f.svc.Report(c.in, f.user)
		if !errors.Is(err, ErrInvalid) || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%+v: got %v, want %q", c.in, err, c.want)
		}
	}
	if _, err := f.svc.Report(Input{TitleID: "nope", Kind: "other"}, f.user); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("unknown title: %v", err)
	}
	if len(f.finder.blocked) != 0 {
		t.Error("a refused report turned a release down")
	}
}

func TestTellOnlyStaysOpenAndCanBeFixedAndReopened(t *testing.T) {
	f := setup(t)
	r, err := f.svc.Report(Input{TitleID: f.film, Kind: "picture", Detail: "blocky", Action: "tell", Source: "player", Note: " blocks after the intro ",
		Context: []byte(`{"position": 1864, "method": "direct"}`)}, f.user)
	if err != nil {
		t.Fatal(err)
	}
	if r.State != "open" || r.FileID != f.filmF || r.Note != "blocks after the intro" || r.Source != "player" || r.ReleaseName != "Dune.Part.Two.2024.1080p.WEB-DL-GRP" {
		t.Fatalf("report: %+v", r)
	}
	if !strings.Contains(string(r.Context), `"position":1864`) || !strings.Contains(string(r.Context), `"server"`) {
		t.Errorf("context lost what the player or the server knew: %s", r.Context)
	}
	if len(f.finder.blocked) != 0 || len(f.finder.searched) != 0 {
		t.Error("only telling the household turned the release down")
	}
	if _, err := f.svc.Report(Input{TitleID: f.film, Kind: "picture", Detail: "wrong_shape"}, f.user); !errors.Is(err, ErrAlready) {
		t.Errorf("the same problem twice: %v", err)
	}
	if _, err := f.svc.Report(Input{TitleID: f.film, Kind: "sound", Action: "tell"}, f.user); err != nil {
		t.Errorf("another kind on the same file is its own problem: %v", err)
	}
	if f.svc.OpenCount() != 2 {
		t.Errorf("open count %d", f.svc.OpenCount())
	}
	if _, err := f.svc.SetState(r.ID, "open", f.user); !errors.Is(err, ErrInvalid) {
		t.Errorf("reopening an open problem: %v", err)
	}
	fixed, err := f.svc.SetState(r.ID, "fixed", f.user)
	if err != nil || fixed.State != "fixed" || fixed.FixedAt == "" || fixed.FixedBy != f.user || fixed.Resolution != "Marked fixed by Nina." {
		t.Fatalf("mark fixed: %v %+v", err, fixed)
	}
	if _, err := f.svc.Replace(r.ID); !errors.Is(err, ErrInvalid) {
		t.Errorf("replacing a fixed problem: %v", err)
	}
	again, err := f.svc.SetState(r.ID, "open", f.user)
	if err != nil || again.State != "open" || again.FixedAt != "" || again.Resolution != "" || again.FixedBy != "" {
		t.Fatalf("reopen: %v %+v", err, again)
	}
	if _, err := f.svc.SetState(r.ID, "gone", f.user); !errors.Is(err, ErrInvalid) {
		t.Errorf("unknown state: %v", err)
	}
}

func TestReplaceTurnsTheReleaseDownAndTheImportClosesIt(t *testing.T) {
	f := setup(t)
	r, err := f.svc.Report(Input{TitleID: f.series, EpisodeID: f.ep1, Kind: "sound", Detail: "wrong_language", Source: "player"}, f.user)
	if err != nil {
		t.Fatal(err)
	}
	// Sound defaults to finding another release.
	if r.State != "replacing" || r.Action != "replace" || r.ReplaceAt == "" {
		t.Fatalf("after the report: %+v", r)
	}
	want := blocked{f.series, "guid-7", "Severance.S02E07.1080p.WEB-DL.DDP5.1.H.265-NOGRP", "Stub", "Reported: Italian audio only."}
	if len(f.finder.blocked) != 1 || f.finder.blocked[0] != want {
		t.Fatalf("blocklisted %+v, want %+v", f.finder.blocked, want)
	}
	if len(f.finder.searched) != 1 || len(f.finder.searched[0]) != 1 || f.finder.searched[0][0] != f.ep1 {
		t.Fatalf("searched %v", f.finder.searched)
	}
	// The file stays in the library while the new one comes.
	if _, err := store.GetFile(f.svc.App.DB(), f.file1); err != nil {
		t.Fatal("the file was removed before its replacement arrived")
	}
	// Asking again searches again but does not blocklist twice.
	f.svc.App.DB().NewQuery(`INSERT INTO blocklist (id, title_id, release_name, reason) VALUES ('b1', {:t}, {:n}, 'x')`).
		Bind(dbx.Params{"t": f.series, "n": want.name}).Execute()
	if again, err := f.svc.Replace(r.ID); err != nil || again.ReplaceAt != r.ReplaceAt {
		t.Fatalf("second replace: %v %+v", err, again)
	}
	if len(f.finder.blocked) != 1 || len(f.finder.searched) != 2 {
		t.Errorf("second replace: %d blocked, %d searches", len(f.finder.blocked), len(f.finder.searched))
	}
	// A problem with another file and a fixed one are left alone.
	other, err := f.svc.Report(Input{TitleID: f.film, Kind: "other", Action: "tell"}, f.user)
	if err != nil {
		t.Fatal(err)
	}
	f.svc.FileReplaced([]string{f.file1}, store.File{ID: "new", ReleaseName: "Severance.S02E07.1080p.ATVP.WEB-DL.H.265-NTb", Path: "/tv/x.mkv"})
	got, _ := f.svc.get(r.ID)
	if got.State != "fixed" || got.Resolution != "Replaced by Severance.S02E07.1080p.ATVP.WEB-DL.H.265-NTb." || got.FixedAt == "" {
		t.Fatalf("after the import: %+v", got)
	}
	if o, _ := f.svc.get(other.ID); o.State != "open" {
		t.Errorf("a problem with another file was closed: %+v", o)
	}
	// Reopened, it no longer replaces anything until someone asks again.
	re, err := f.svc.SetState(r.ID, "open", f.user)
	if err != nil || re.State != "open" || re.Action != "tell" || re.ReplaceAt != "" {
		t.Fatalf("reopen after a replacement: %v %+v", err, re)
	}
}

func TestReplaceNeedsTheFile(t *testing.T) {
	f := setup(t)
	r, err := f.svc.Report(Input{TitleID: f.series, EpisodeID: f.ep1, Kind: "picture", Action: "tell"}, f.user)
	if err != nil {
		t.Fatal(err)
	}
	_ = store.Exec(f.svc.App.DB(), `DELETE FROM files WHERE id = {:id}`, dbx.Params{"id": f.file1})
	if _, err := f.svc.Replace(r.ID); !errors.Is(err, ErrInvalid) {
		t.Errorf("replace without a file: %v", err)
	}
	views, err := f.svc.List("open", "")
	if err != nil || len(views) != 1 || !views[0].FileGone || views[0].Season != 2 || views[0].Number != 7 || views[0].Reporter.Name != "Nina" || views[0].Label != "Picture" {
		t.Fatalf("list: %v %+v", err, views)
	}
}

func TestSubtitleFixesCloseOnlySubtitleProblems(t *testing.T) {
	f := setup(t)
	subs, err := f.svc.Report(Input{TitleID: f.film, Kind: "subtitles", Detail: "off"}, f.user)
	if err != nil || subs.Action != "subtitles" || subs.State != "open" {
		t.Fatalf("subtitles report: %v %+v", err, subs)
	}
	sound, _ := f.svc.Report(Input{TitleID: f.film, Kind: "sound", Action: "subtitles"}, f.user)
	if sound.Action != "tell" {
		t.Errorf("a sound problem cannot be fixed with the subtitle tools: %q", sound.Action)
	}
	f.svc.SubtitlesFixed(f.filmF, "Dutch subtitle from Podnapisi.", f.user)
	if got, _ := f.svc.get(subs.ID); got.State != "fixed" || got.Resolution != "Dutch subtitle from Podnapisi." {
		t.Errorf("subtitles: %+v", got)
	}
	if got, _ := f.svc.get(sound.ID); got.State != "open" {
		t.Errorf("sound was closed by a subtitle fix: %+v", got)
	}
}

func TestFixedLatelyKeepsThirtyDays(t *testing.T) {
	f := setup(t)
	now := time.Date(2026, 11, 16, 12, 0, 0, 0, time.UTC)
	f.svc.Now = func() time.Time { return now }
	a, _ := f.svc.Report(Input{TitleID: f.film, Kind: "picture", Action: "tell"}, f.user)
	b, _ := f.svc.Report(Input{TitleID: f.film, Kind: "sound", Action: "tell"}, f.user)
	f.svc.Now = func() time.Time { return now.Add(-40 * 24 * time.Hour) }
	_, _ = f.svc.SetState(a.ID, "fixed", f.user)
	f.svc.Now = func() time.Time { return now.Add(-2 * 24 * time.Hour) }
	_, _ = f.svc.SetState(b.ID, "fixed", f.user)
	f.svc.Now = func() time.Time { return now }
	views, err := f.svc.List("fixed", "")
	if err != nil || len(views) != 1 || views[0].ID != b.ID || views[0].FixedBy == nil || views[0].FixedBy.Name != "Nina" {
		t.Fatalf("fixed lately: %v %+v", err, views)
	}
	if open, _ := f.svc.List("open", ""); len(open) != 0 {
		t.Errorf("open: %+v", open)
	}
}

func TestFactsSayWhatTheFileIsHeardIn(t *testing.T) {
	series := store.Title{Kind: "series", OriginalLanguage: "en"}
	cases := []struct {
		release string
		audio   []string
		title   store.Title
		mis     bool
		want    string
	}{
		{"Severance.S02E07.1080p.WEB-DL.H.265-NOGRP", []string{"ita"}, series, true, "This file has Italian audio only; its original language is English."},
		{"Film.2020.GERMAN.1080p.WEB.H264-GRP", []string{"eng"}, store.Title{Kind: "film", OriginalLanguage: "en"}, true, "This file has English audio only; the release name said German."},
		{"Show.S01E01.1080p.WEB.H264-GRP", []string{"eng", "dut"}, series, false, "This file has English and Dutch audio."},
		{"Show.S01E01.1080p.WEB.H264-GRP", []string{"und"}, series, false, "The audio tracks of this file do not say their language."},
		{"Show.S01E01.1080p.WEB.H264-GRP", []string{"ita", ""}, series, false, "This file has Italian audio."},
		{"Show.S01E01.1080p.WEB.H264-GRP", nil, series, false, ""},
	}
	for _, c := range cases {
		f := store.File{ID: "f", ReleaseName: c.release, MediaInfo: []byte(audioInfo(c.audio...))}
		if c.audio == nil {
			f.MediaInfo = []byte("null")
		}
		got := FactsOf(f, c.title)
		if got.Sentence != c.want || got.Mismatch != c.mis {
			t.Errorf("%s %v: %q (mismatch %v), want %q", c.release, c.audio, got.Sentence, got.Mismatch, c.want)
		}
	}
	// Without a release name the file name stands in.
	if got := FactsOf(store.File{Path: "/x/Film (2020) [WEBDL-1080p].mkv"}, series); got.Release != "Film (2020) [WEBDL-1080p]" {
		t.Errorf("release of a scanned file: %q", got.Release)
	}
}

func TestOpenSubtitleProblemsListsOnlyOpenSubtitleOnes(t *testing.T) {
	f := setup(t)
	if _, err := f.svc.Report(Input{TitleID: f.film, Kind: "subtitles", Detail: "off"}, f.user); err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.Report(Input{TitleID: f.film, Kind: "sound", Detail: "no_sound"}, f.user); err != nil {
		t.Fatal(err)
	}
	open := f.svc.OpenSubtitleProblems()
	if len(open) != 1 || !strings.HasPrefix(open[f.filmF], "Subtitles: out of sync, reported by ") {
		t.Fatalf("open subtitle problems: %v", open)
	}
	f.svc.SubtitlesFixed(f.filmF, "", f.user)
	if open := f.svc.OpenSubtitleProblems(); len(open) != 0 {
		t.Errorf("after the fix: %v", open)
	}
}

// A file the scan found has no release name the indexers know: turning it down also blocklists what it is, from its
// file name, the library (season and episode) and ffprobe (resolution, codec, size).
func TestTurningDownAScannedFileBlocklistsItsIdentity(t *testing.T) {
	f := setup(t)
	db := f.svc.App.DB()
	info := probe.Info{Container: "mkv", Video: &probe.Video{Codec: "hevc", Width: 1920, Height: 800},
		Audio: []probe.Audio{{Codec: "eac3", Language: "ita"}}}
	scanned, err := store.Insert(db, "files", dbx.Params{"title_id": f.series, "path": "/tv/Severance/Season 02/Severance - S02E08 - Sweet Vitriol.mkv",
		"size": 3 << 30, "media_info": store.JSON(info), "subtitles": "[]"})
	if err != nil {
		t.Fatal(err)
	}
	if err := store.Update(db, "episodes", f.ep2, dbx.Params{"file_id": scanned}); err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.Report(Input{TitleID: f.series, EpisodeID: f.ep2, Kind: "sound", Detail: "wrong_language"}, f.user); err != nil {
		t.Fatal(err)
	}
	if len(f.finder.prints) != 1 {
		t.Fatalf("fingerprints blocklisted: %+v", f.finder.prints)
	}
	fp := f.finder.prints[0]
	if fp.Season != 2 || len(fp.Episodes) != 1 || fp.Episodes[0] != 8 || fp.Resolution != 1080 || fp.Codec != "h265" || fp.Size != 3<<30 || fp.Group != "" {
		t.Errorf("fingerprint: %+v", fp)
	}
	if !fp.Usable() {
		t.Error("a fingerprint of a probed file with a size should be usable")
	}
}

func TestTurningDownAGrabbedFileAlsoBlocklistsItsGroupAndQuality(t *testing.T) {
	f := setup(t)
	if _, err := f.svc.Report(Input{TitleID: f.film, Kind: "picture", Detail: "blocky"}, f.user); err != nil {
		t.Fatal(err)
	}
	if len(f.finder.prints) != 1 {
		t.Fatalf("fingerprints: %+v", f.finder.prints)
	}
	fp := f.finder.prints[0]
	if fp.Group != "grp" || fp.Resolution != 1080 || fp.Year != 2024 || len(fp.Episodes) != 0 {
		t.Errorf("fingerprint: %+v", fp)
	}
}

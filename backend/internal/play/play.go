// @file play.go
// @description Playback: the plan for a file on a device (play as is, or repackage as HLS; never re-encode), signed stream URLs that work without a sign-in header (the <video> element, Chromecast and AirPlay cannot send one), the HLS sessions, and subtitles as WebVTT from sidecar files or text tracks inside the file.
// Used by: internal/server (wiring, /v1 and /stream routes).
//
// Stream URLs carry a token in the path, not the query, so the relative segment URLs of an HLS playlist keep it.
// Tokens last 12 hours and name what they open ("file:<id>", "session:<id>", "sub:<file>:<track>").
package play

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/router"
	"github.com/jessevl/frameer/go/apierr"

	"reel/internal/library"
	"reel/internal/logbook"
	"reel/internal/naming"
	"reel/internal/outside"
	"reel/internal/probe"
	"reel/internal/settings"
	"reel/internal/store"
	"reel/internal/stream"
	"reel/internal/subtitles"
)

// TokenTTL is how long a stream URL works.
const TokenTTL = 12 * time.Hour

// Service is playback.
type Service struct {
	App       core.App
	Settings  *settings.Service
	Clients   *outside.Clients
	Library   *library.Service
	Streams   *stream.Manager
	Signer    stream.Signer
	Prober    *probe.Prober
	FFmpeg    string
	DataDir   string
	Log       *slog.Logger
	Now       func() time.Time
	revokedMu sync.RWMutex
	revokedBy map[stream.Tag]bool
	// Subs searches, chooses and fixes subtitles (internal/subtitles); set by the server.
	Subs *subtitles.Service
}

// New returns the playback service. key signs stream URLs (derived from SECRET_KEY).
func New(app core.App, svc *settings.Service, clients *outside.Clients, lib *library.Service, prober *probe.Prober, dataDir string, key []byte) *Service {
	return &Service{
		App: app, Settings: svc, Clients: clients, Library: lib, Prober: prober, DataDir: dataDir, Log: app.Logger(),
		Signer: stream.Signer{Key: key}, FFmpeg: "ffmpeg", Now: time.Now,
		Streams: &stream.Manager{Dir: filepath.Join(dataDir, "stream"), IdleTimeout: 3 * time.Minute, MaxSessions: 4},
	}
}

// Register adds the /v1 playback routes.
func (s *Service) Register(g *router.RouterGroup[*core.RequestEvent]) {
	g.POST("/play/{fileId}", s.plan)
	g.POST("/play/sessions/{id}/ping", s.ping)
	g.DELETE("/play/sessions/{id}", s.closeSession)
	g.PUT("/progress", s.putProgress)
	g.POST("/progress/watched", s.markWatched)
	g.GET("/tonight", s.tonight)
	g.GET("/files/{id}/subtitles/preview", s.previewSubtitle)
}

// RegisterStreams adds the public /stream routes (the token in the path is the permission).
func (s *Service) RegisterStreams(r *router.Router[*core.RequestEvent]) {
	r.GET("/stream/file/{token}/{fileId}/{name}", s.serveFile)
	r.GET("/stream/hls/{token}/{sessionId}/{name}", s.serveHLS)
	r.GET("/stream/sub/{token}/{fileId}/{track}", s.serveSubtitle)
	r.OPTIONS("/stream/{path...}", func(e *core.RequestEvent) error {
		stream.CORS(e.Response)
		return e.NoContent(http.StatusNoContent)
	})
}

// Track is a subtitle track the player can load.
type Track struct {
	ID       string `json:"id"` // "s0" sidecar, "e3" embedded stream 3
	Label    string `json:"label"`
	Language string `json:"language"`
	Forced   bool   `json:"forced"`
	HI       bool   `json:"hi"`
	URL      string `json:"url"`
	Default  bool   `json:"default"`
	// HLSName is the track's name in the stream's master playlist (unique per file); a player that hands the stream
	// to a TV (AirPlay) finds the track by it.
	HLSName string `json:"hls_name"`
}

// AudioTrack is an audio track of the file.
type AudioTrack struct {
	Stream   int    `json:"stream"`
	Label    string `json:"label"`
	Language string `json:"language"`
	Playable bool   `json:"playable"`
	Selected bool   `json:"selected"`
}

// Chapter is a chapter marker in an answer. Times are plain nanoseconds, not time.Duration: PocketBase writes JSON with
// encoding/json/v2, which refuses a Duration after the 200 header is out, so the player would get a broken plan.
type Chapter struct {
	Start int64
	End   int64
	Title string
}

func chapters(in []probe.Chapter) []Chapter {
	out := make([]Chapter, 0, len(in))
	for _, c := range in {
		out = append(out, Chapter{Start: c.Start.Nanoseconds(), End: c.End.Nanoseconds(), Title: c.Title})
	}
	return out
}

// PlanResponse is what the player needs to start.
type PlanResponse struct {
	Method string `json:"method"`
	Reason string `json:"reason"`
	URL    string `json:"url"`
	HLS    bool   `json:"hls"`
	MIME   string `json:"mime"`
	// MasterURL: the same remux stream as URL with the subtitles listed in it, for players that pass the stream on
	// to a TV that draws its own subtitles (Safari's AirPlay). Empty for direct play.
	MasterURL string       `json:"master_url"`
	SessionID string       `json:"session_id"`
	StartAt   float64      `json:"start_at"` // media time of the stream's 0 (remux sessions started part-way)
	Duration  float64      `json:"duration"`
	Video     string       `json:"video"`
	Audio     []AudioTrack `json:"audio"`
	Subtitles []Track      `json:"subtitles"`
	Summary   string       `json:"summary"`
	Chapters  []Chapter    `json:"chapters"`
	Resume    float64      `json:"resume"` // the person's saved position
	Item      Item         `json:"item"`
	Next      *Item        `json:"next"`
	Download  string       `json:"download"` // direct file URL, for "Open in VLC/Infuse" when unplayable
	// AudioConvert: the selected audio is re-encoded to AAC by the remux (the picture is copied).
	AudioConvert bool `json:"audio_convert"`
}

// Item is what is playing.
type Item struct {
	TitleID   string `json:"title_id"`
	EpisodeID string `json:"episode_id"`
	FileID    string `json:"file_id"`
	Kind      string `json:"kind"`
	Title     string `json:"title"`
	Subtitle  string `json:"subtitle"` // "S2 E7 · Chikhai Bardo"
	Backdrop  string `json:"backdrop"`
	Poster    string `json:"poster"`
	Logo      string `json:"logo"`
	Still     string `json:"still"`
}

func (s *Service) now() time.Time { return s.Now().UTC() }

func (s *Service) info(ctx context.Context, f store.File) (probe.Info, error) {
	var info probe.Info
	store.Decode(f.MediaInfo, &info)
	if info.Video != nil || len(info.Audio) > 0 {
		return info, nil
	}
	if s.Prober == nil {
		return info, fmt.Errorf("no media facts for this file")
	}
	info, err := s.Prober.Probe(ctx, f.Path)
	if err != nil {
		return info, err
	}
	_ = store.Update(s.App.DB(), "files", f.ID, dbx.Params{"media_info": store.JSON(info), "probed_at": store.Now()})
	return info, nil
}

// PlanRequest is what a player says about itself and what it wants to play.
type PlanRequest struct {
	Caps      stream.ClientCaps `json:"caps"`
	AudioLang string            `json:"audio_lang"`
	Audio     *int              `json:"audio_stream"`
	Start     float64           `json:"start"`
	EpisodeID string            `json:"episode_id"`
	// Owner keeps the remux session to one player that Reel commands itself ("tv:<id>"); never set by a request.
	Owner string `json:"-"`
}

// PlanError is a plan that could not be made, with the HTTP status that says why.
type PlanError struct {
	Status  int
	Message string
	Err     error // set for a fault of Reel's own (status 500)
}

func (e *PlanError) Error() string { return e.Message }

func (s *Service) plan(e *core.RequestEvent) error {
	var body PlanRequest
	if err := json.NewDecoder(http.MaxBytesReader(e.Response, e.Request.Body, 64<<10)).Decode(&body); err != nil {
		return apierr.BadRequest(e, "Request body must be JSON")
	}
	res, perr := s.Plan(e.Request.Context(), e.Auth.Id, e.Auth.GetString("name"), e.Request.PathValue("fileId"), body)
	if perr != nil {
		if perr.Err != nil {
			return apierr.Internal(e, perr.Err)
		}
		return apierr.Write(e, perr.Status, perr.Message)
	}
	return e.JSON(http.StatusOK, res)
}

// Plan decides how fileID plays on a device with these caps for this person, starts the remux session when one is
// needed, and writes the "started" line to Logs. The HTTP route and the TV service (which plans for an Apple TV) share it.
func (s *Service) Plan(ctx context.Context, userID, userName, fileID string, body PlanRequest) (PlanResponse, *PlanError) {
	f, err := store.GetFile(s.App.DB(), fileID)
	if err != nil {
		return PlanResponse{}, &PlanError{Status: http.StatusNotFound, Message: "Not found"}
	}
	if _, err := os.Stat(f.Path); err != nil {
		return PlanResponse{}, &PlanError{Status: http.StatusGone, Message: "The file is no longer on disk. Rescan the title or search for it again."}
	}
	info, err := s.info(ctx, f)
	if err != nil {
		return PlanResponse{}, &PlanError{Status: http.StatusUnprocessableEntity, Message: "Reel could not read this file (ffprobe failed)."}
	}
	lang := body.AudioLang
	if lang == "" {
		lang = s.Settings.UserString(userID, "player.audio_lang")
	}
	t, _ := store.GetTitle(s.App.DB(), f.TitleID)
	if lang == "" || lang == "original" {
		lang = t.OriginalLanguage
	}
	pl := stream.Decide(info, body.Caps, lang)
	if body.Audio != nil {
		// A track the person picked: plan as if it were the preferred language, then force it.
		for _, a := range info.Audio {
			if a.StreamIndex == *body.Audio {
				pl = stream.Decide(info, body.Caps, a.Language)
				if pl.AudioStream != a.StreamIndex && pl.Method != stream.Unplayable {
					stream.UseAudio(&pl, a, body.Caps)
				}
			}
		}
	}
	now := s.now()
	res := PlanResponse{
		Method: string(pl.Method), AudioConvert: pl.AudioConvert, Reason: pl.Reason, HLS: pl.HLS, Duration: info.Duration.Seconds(),
		Summary: info.Summary(), Chapters: chapters(info.Chapters),
		Download: "/stream/file/" + s.Signer.SignFor("file:"+f.ID, stream.TagFor(userID), TokenTTL, now) + "/" + f.ID + "/" + urlName(f.Path),
	}
	if info.Video != nil {
		res.Video = fmt.Sprintf("%s %dp", strings.ToUpper(info.Video.Codec), info.Resolution())
	}
	for _, a := range info.Audio {
		res.Audio = append(res.Audio, AudioTrack{
			Stream: a.StreamIndex, Label: audioLabel(a), Language: a.Language,
			Playable: playableAudio(a.Codec, body.Caps) || (pl.Method != stream.Unplayable && stream.CanConvertAudio(a.Codec, body.Caps)), Selected: a.StreamIndex == pl.AudioStream,
		})
	}
	if res.Audio == nil {
		res.Audio = []AudioTrack{}
	}
	switch pl.Method {
	case stream.Direct:
		res.URL, res.MIME = res.Download, stream.ContentType(f.Path)
	case stream.Remux:
		start := time.Duration(body.Start * float64(time.Second))
		sess, err := s.Streams.OpenFor(body.Owner, f.ID, f.Path, pl, start)
		if err != nil {
			return PlanResponse{}, &PlanError{Status: http.StatusInternalServerError, Message: "The stream could not be started.", Err: fmt.Errorf("start the HLS session: %w", err)}
		}
		res.SessionID, res.StartAt = sess.ID, sess.StartAt.Seconds()
		res.URL = "/stream/hls/" + s.Signer.SignFor("session:"+sess.ID, stream.TagFor(userID), TokenTTL, now) + "/" + sess.ID + "/index.m3u8"
		res.MasterURL = strings.TrimSuffix(res.URL, "index.m3u8") + "master.m3u8"
		res.MIME = "application/vnd.apple.mpegurl"
	}
	res.Subtitles = s.tracks(f, info, userID, t, playingAudioLang(info, pl, t))
	res.Item, res.Next = s.items(f, body.EpisodeID)
	var pos float64
	_ = s.App.DB().NewQuery(`SELECT position FROM progress WHERE user_id = {:u} AND title_id = {:t} AND episode_id = {:e} AND finished = 0`).
		Bind(dbx.Params{"u": userID, "t": f.TitleID, "e": res.Item.EpisodeID}).Row(&pos)
	res.Resume = pos
	how := map[string]string{"direct": "plays as is", "remux": "repackaged as HLS, nothing re-encoded", "unplayable": "this device cannot decode it"}[res.Method]
	if pl.AudioConvert {
		how = "repackaged as HLS, audio converted to AAC"
	}
	what := res.Item.Title
	if ep, _, _ := strings.Cut(res.Item.Subtitle, " · "); ep != "" {
		what += " " + ep
	}
	logbook.Info(logbook.Playback, fmt.Sprintf("%s started %s: %s.", userName, what, how), "video", res.Video, "start", fmt.Sprintf("%.0f s", body.Start))
	return res, nil
}

func urlName(path string) string {
	base := filepath.Base(path)
	ext := filepath.Ext(base)
	return "video" + strings.ToLower(ext)
}

func playableAudio(codec string, caps stream.ClientCaps) bool {
	codec = strings.ToLower(codec)
	for _, a := range caps.Audio {
		if strings.EqualFold(a, codec) || (codec == "eac3" && strings.EqualFold(a, "ec-3")) {
			return true
		}
	}
	return false
}

func audioLabel(a probe.Audio) string {
	parts := []string{}
	if a.Language != "" {
		parts = append(parts, langName(a.Language))
	}
	parts = append(parts, probe.CodecName(a.Codec, a.Profile))
	switch a.Channels {
	case 1:
		parts = append(parts, "mono")
	case 2:
		parts = append(parts, "stereo")
	case 6:
		parts = append(parts, "5.1")
	case 8:
		parts = append(parts, "7.1")
	}
	if a.Commentary {
		parts = append(parts, "commentary")
	} else if a.Title != "" && len(a.Title) < 40 {
		parts = append(parts, "· "+a.Title)
	}
	return strings.Join(parts, " ")
}

var langNames = map[string]string{"nl": "Nederlands", "en": "English", "de": "Deutsch", "fr": "Français", "es": "Español", "it": "Italiano", "ja": "日本語", "ko": "한국어", "sv": "Svenska", "da": "Dansk", "no": "Norsk", "fi": "Suomi", "pt": "Português", "pl": "Polski", "ru": "Русский", "zh": "中文", "tr": "Türkçe", "ar": "العربية"}

func langName(code string) string {
	if n, ok := langNames[code]; ok {
		return n
	}
	if code == "" {
		return "Unknown"
	}
	return strings.ToUpper(code)
}

// defaultSubtitleLang is the language subtitles show in until the person picks one, and defaultSubtitleMode when they
// show: on every title, also when the audio is English.
const (
	defaultSubtitleLang = "en"
	defaultSubtitleMode = "always"
)

// playingAudioLang is the language of the audio track the plan plays, else the title's original language.
func playingAudioLang(info probe.Info, pl stream.Plan, t store.Title) string {
	for _, a := range info.Audio {
		if a.StreamIndex == pl.AudioStream && a.Language != "" && a.Language != "und" {
			return a.Language
		}
	}
	return t.OriginalLanguage
}

// tracks lists the subtitles a player can load: sidecar files and text tracks inside the file. audioLang is the
// language of the audio that plays.
func (s *Service) tracks(f store.File, info probe.Info, userID string, t store.Title, audioLang string) []Track {
	now := s.now()
	want := s.Settings.UserString(userID, "player.subtitle_lang")
	if want == "" {
		want = defaultSubtitleLang
	}
	mode := s.Settings.UserString(userID, "player.subtitles") // off, auto (foreign audio only), always
	if mode == "" {
		mode = defaultSubtitleMode
	}
	out := []Track{}
	add := func(id, label, lang string, forced, hi bool) {
		tok := s.Signer.SignFor("sub:"+f.ID+":"+id, stream.TagFor(userID), TokenTTL, now)
		out = append(out, Track{ID: id, Label: label, Language: lang, Forced: forced, HI: hi, URL: "/stream/sub/" + tok + "/" + f.ID + "/" + id + ".vtt"})
	}
	for i, sc := range f.SidecarList() {
		label := langName(sc.Language)
		if sc.Forced {
			label += " (forced)"
		}
		if sc.HI {
			label += " (SDH)"
		}
		add("s"+strconv.Itoa(i), label, sc.Language, sc.Forced, sc.HI)
	}
	for _, sub := range info.Subtitles {
		if !sub.TextBased {
			continue
		}
		label := langName(sub.Language) + " (in file)"
		if sub.Forced {
			label = langName(sub.Language) + " (forced, in file)"
		}
		add("e"+strconv.Itoa(sub.StreamIndex), label, sub.Language, sub.Forced, sub.HearingImpaired)
	}
	// Default: the preferred language when subtitles are "always", or when "auto" and the audio that plays is not
	// in the person's own language.
	pick := -1
	if mode != "off" {
		understands := want == audioLang
		if mode == "always" || !understands {
			for i, tr := range out {
				if tr.Language == want && !tr.Forced {
					pick = i
					break
				}
			}
		}
	}
	if pick >= 0 {
		out[pick].Default = true
	}
	labels := make([]string, len(out))
	for i, tr := range out {
		labels[i] = tr.Label
	}
	for i, name := range stream.UniqueNames(labels) {
		out[i].HLSName = name
	}
	return out
}

// items describes what plays and, for an episode, the next one with a file.
func (s *Service) items(f store.File, episodeID string) (Item, *Item) {
	db := s.App.DB()
	t, _ := store.GetTitle(db, f.TitleID)
	it := Item{TitleID: t.ID, FileID: f.ID, Kind: t.Kind, Title: t.Title, Backdrop: t.Backdrop, Poster: t.Poster, Logo: t.Logo}
	if t.Kind == "film" {
		if t.Year > 0 {
			it.Subtitle = strconv.Itoa(t.Year)
		}
		return it, nil
	}
	var ep store.Episode
	var err error
	if episodeID != "" {
		ep, err = store.GetEpisode(db, episodeID)
	} else {
		err = db.Select("*").From("episodes").Where(dbx.HashExp{"file_id": f.ID}).OrderBy("season", "number").Limit(1).One(&ep)
	}
	if err != nil {
		return it, nil
	}
	it.EpisodeID, it.Subtitle, it.Still = ep.ID, episodeLabel(ep), ep.Still
	var next store.Episode
	err = db.NewQuery(`SELECT * FROM episodes WHERE title_id = {:t} AND file_id != '' AND file_id != {:f} AND season > 0 AND
		(season > {:s} OR (season = {:s} AND number > {:n})) ORDER BY season, number LIMIT 1`).
		Bind(dbx.Params{"t": t.ID, "f": f.ID, "s": ep.Season, "n": ep.Number}).One(&next)
	if err != nil {
		return it, nil
	}
	n := Item{TitleID: t.ID, EpisodeID: next.ID, FileID: next.FileID, Kind: "series", Title: t.Title, Subtitle: episodeLabel(next), Backdrop: t.Backdrop, Poster: t.Poster, Still: next.Still}
	return it, &n
}

func episodeLabel(e store.Episode) string {
	l := fmt.Sprintf("S%d E%d", e.Season, e.Number)
	if e.Name != "" {
		l += " · " + e.Name
	}
	return l
}

func (s *Service) ping(e *core.RequestEvent) error {
	if _, ok := s.Streams.Get(e.Request.PathValue("id")); !ok {
		return apierr.NotFound(e, "The session ended; start playing again.")
	}
	s.touch(e.Request.PathValue("id"))
	return e.NoContent(http.StatusNoContent)
}

// touch keeps a session alive by asking for its playlist (the Manager counts any request).
func (s *Service) touch(id string) {
	rec := &discard{h: http.Header{}}
	req, _ := http.NewRequest(http.MethodHead, "/", nil)
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	s.Streams.ServeHLS(rec, req.WithContext(ctx), id, "index.m3u8")
}

type discard struct{ h http.Header }

func (d *discard) Header() http.Header         { return d.h }
func (d *discard) Write(b []byte) (int, error) { return len(b), nil }
func (d *discard) WriteHeader(int)             {}

func (s *Service) closeSession(e *core.RequestEvent) error {
	s.Streams.Close(e.Request.PathValue("id"))
	return e.NoContent(http.StatusNoContent)
}

// verify checks the token in the path. A refused one is logged (never the token), because the people asking are cast
// receivers and AirPlay targets, whose own errors nobody sees: a refusal here is how Logs shows that a TV did reach Reel.
func (s *Service) verify(e *core.RequestEvent, subject string) bool {
	tag, err := s.Signer.VerifyTag(e.Request.PathValue("token"), subject, s.now())
	if err == nil && !s.IsRevoked(tag) {
		return true
	}
	why := "the link is not valid"
	if errors.Is(err, stream.ErrTokenExpired) {
		why = "the link has expired"
	}
	kind, _, _ := strings.Cut(subject, ":")
	logbook.Warn(logbook.Playback, "A player was refused a stream: "+why+".", "kind", kind, "from", e.Request.RemoteAddr, "agent", e.Request.UserAgent())
	return false
}

func (s *Service) serveFile(e *core.RequestEvent) error {
	id := e.Request.PathValue("fileId")
	if !s.verify(e, "file:"+id) {
		return e.ForbiddenError("This link has expired.", nil)
	}
	f, err := store.GetFile(s.App.DB(), id)
	if err != nil {
		return e.NotFoundError("", nil)
	}
	if !s.inLibrary(f.Path) {
		return e.ForbiddenError("", nil)
	}
	stream.ServeFile(e.Response, e.Request, f.Path)
	return nil
}

func (s *Service) inLibrary(path string) bool {
	return naming.Within(s.Library.Root("series"), path) || naming.Within(s.Library.Root("film"), path)
}

func (s *Service) serveHLS(e *core.RequestEvent) error {
	id := e.Request.PathValue("sessionId")
	if !s.verify(e, "session:"+id) {
		return e.ForbiddenError("This link has expired.", nil)
	}
	name := e.Request.PathValue("name")
	if track, ext, ok := stream.SubFile(name); ok || name == "master.m3u8" {
		return s.serveHLSExtra(e, id, name, track, ext)
	}
	s.Streams.ServeHLS(e.Response, e.Request, id, name)
	return nil
}

// serveHLSExtra serves what a session has beside ffmpeg's own files: the master playlist that lists the subtitles,
// and each subtitle as a one-file WebVTT playlist timed from the session's start (stream/master.go).
func (s *Service) serveHLSExtra(e *core.RequestEvent, id, name, track, ext string) error {
	stream.CORS(e.Response)
	sess, ok := s.Streams.Get(id)
	if !ok {
		return e.NotFoundError("", nil)
	}
	f, err := store.GetFile(s.App.DB(), sess.FileID)
	if err != nil {
		return e.NotFoundError("", nil)
	}
	info, err := s.info(e.Request.Context(), f)
	if err != nil {
		return e.NotFoundError("", nil)
	}
	h := e.Response.Header()
	h.Set("Cache-Control", "no-cache")
	switch {
	case name == "master.m3u8":
		var subs []stream.SubRendition
		for _, tr := range s.tracks(f, info, "", store.Title{}, "") {
			subs = append(subs, stream.SubRendition{ID: tr.ID, Name: tr.HLSName, Language: tr.Language, HI: tr.HI})
		}
		h.Set("Content-Type", "application/vnd.apple.mpegurl")
		_, _ = e.Response.Write(stream.MasterPlaylist(info.Bitrate, subs, e.Request.URL.Query().Get("sub")))
	case ext == "m3u8":
		h.Set("Content-Type", "application/vnd.apple.mpegurl")
		_, _ = e.Response.Write(stream.SubtitlePlaylist(track, info.Duration-sess.StartAt))
	default:
		vtt, err := s.subtitle(e.Request.Context(), f, track)
		if err != nil {
			s.Log.Debug("subtitle unavailable", "file", f.ID, "track", track, "error", err)
			return e.NotFoundError("", nil)
		}
		if sess.StartAt > 0 {
			vtt = stream.OffsetVTT(vtt, -sess.StartAt)
		}
		h.Set("Content-Type", "text/vtt; charset=utf-8")
		_, _ = e.Response.Write(stream.HLSVTT(vtt))
	}
	return nil
}

func (s *Service) serveSubtitle(e *core.RequestEvent) error {
	fileID := e.Request.PathValue("fileId")
	track := strings.TrimSuffix(e.Request.PathValue("track"), ".vtt")
	if !s.verify(e, "sub:"+fileID+":"+track) {
		return e.ForbiddenError("This link has expired.", nil)
	}
	f, err := store.GetFile(s.App.DB(), fileID)
	if err != nil {
		return e.NotFoundError("", nil)
	}
	vtt, err := s.subtitle(e.Request.Context(), f, track)
	if err != nil {
		s.Log.Debug("subtitle unavailable", "file", fileID, "track", track, "error", err)
		return e.NotFoundError("", nil)
	}
	if off, err := strconv.ParseFloat(e.Request.URL.Query().Get("offset"), 64); err == nil && off != 0 {
		vtt = stream.OffsetVTT(vtt, -time.Duration(off*float64(time.Second)))
	}
	stream.CORS(e.Response)
	e.Response.Header().Set("Content-Type", "text/vtt; charset=utf-8")
	e.Response.Header().Set("Cache-Control", "private, max-age=3600")
	_, _ = e.Response.Write(vtt)
	return nil
}

// subtitle returns a track as WebVTT, converting sidecar files and extracting embedded text tracks (cached on disk).
func (s *Service) subtitle(ctx context.Context, f store.File, track string) ([]byte, error) {
	if len(track) < 2 {
		return nil, fmt.Errorf("bad track")
	}
	if track[0] == 'p' {
		// A preview from the subtitle chooser (subtitles.go); the key is hex.
		if _, err := hex.DecodeString(track[1:]); err != nil {
			return nil, fmt.Errorf("bad track")
		}
		return os.ReadFile(s.previewPath(f.ID, track[1:]))
	}
	n, err := strconv.Atoi(track[1:])
	if err != nil {
		return nil, err
	}
	switch track[0] {
	case 's':
		list := f.SidecarList()
		if n < 0 || n >= len(list) || !s.inLibrary(list[n].Path) {
			return nil, fmt.Errorf("no such sidecar")
		}
		data, err := os.ReadFile(list[n].Path)
		if err != nil {
			return nil, err
		}
		switch strings.ToLower(filepath.Ext(list[n].Path)) {
		case ".vtt":
			return data, nil
		case ".ass", ".ssa":
			return stream.ASSToVTT(data)
		default:
			return stream.SRTToVTT(data)
		}
	case 'e':
		cache := filepath.Join(s.DataDir, "stream", "subs", fmt.Sprintf("%s-%d.vtt", f.ID, n))
		if data, err := os.ReadFile(cache); err == nil {
			return data, nil
		}
		ctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
		defer cancel()
		data, err := probe.ExecRunner(ctx, s.FFmpeg, stream.ExtractArgs(f.Path, n)...)
		if err != nil {
			return nil, err
		}
		_ = os.MkdirAll(filepath.Dir(cache), 0o755)
		_ = os.WriteFile(cache, data, 0o644)
		return data, nil
	}
	return nil, fmt.Errorf("bad track")
}

// Revoke stops every signed stream link made for this person (their access ended). Links made for nobody in
// particular and for other people keep working.
func (s *Service) Revoke(userID string) {
	s.revokedMu.Lock()
	defer s.revokedMu.Unlock()
	if s.revokedBy == nil {
		s.revokedBy = map[stream.Tag]bool{}
	}
	s.revokedBy[stream.TagFor(userID)] = true
}

// Restore lets a person's links work again (their access came back; links made before it work until they expire).
func (s *Service) Restore(userID string) {
	s.revokedMu.Lock()
	defer s.revokedMu.Unlock()
	delete(s.revokedBy, stream.TagFor(userID))
}

// LoadRevoked revokes the links of every disabled account, at start.
func (s *Service) LoadRevoked() error {
	var ids []string
	if err := s.App.DB().NewQuery(`SELECT id FROM users WHERE disabled = 1`).Column(&ids); err != nil {
		return fmt.Errorf("list disabled people: %w", err)
	}
	for _, id := range ids {
		s.Revoke(id)
	}
	return nil
}

func (s *Service) IsRevoked(tag stream.Tag) bool {
	s.revokedMu.RLock()
	defer s.revokedMu.RUnlock()
	return s.revokedBy[tag]
}

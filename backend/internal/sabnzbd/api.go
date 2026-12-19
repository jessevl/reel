// @file api.go
// @description The SABnzbd calls Reel makes: version and key check, categories, adding NZBs (upload or URL), the queue,
// the history, and per-job delete, pause and resume. SABnzbd 4.x sends many numbers as strings ("mb": "3049.61",
// "percentage": "64") and some as numbers, so the decoders accept both.
// Used by: the download, import and settings services.
package sabnzbd

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"math"
	"mime/multipart"
	"net/http"
	"net/textproto"
	"net/url"
	"path"
	"strconv"
	"strings"
	"time"
	"unicode"
)

// Priority is SABnzbd's job priority.
type Priority int

const (
	// PriorityDefault leaves the priority to the category.
	PriorityDefault Priority = -100
	PriorityLow     Priority = -1
	PriorityNormal  Priority = 0
	PriorityHigh    Priority = 1
	PriorityForce   Priority = 2
)

// Version returns SABnzbd's version, such as "4.3.3".
func (c *Client) Version(ctx context.Context) (string, error) {
	var out struct {
		Version string `json:"version"`
	}
	if err := c.get(ctx, url.Values{"mode": {"version"}}, &out); err != nil {
		return "", err
	}
	if out.Version == "" {
		return "", fmt.Errorf("SABnzbd version: %w", ErrNotAPI)
	}
	return out.Version, nil
}

// Check verifies the key with a full-access call (mode=version accepts any key on many setups, the queue does not).
func (c *Client) Check(ctx context.Context) error {
	var out struct {
		Queue *struct{} `json:"queue"`
	}
	if err := c.get(ctx, url.Values{"mode": {"queue"}, "limit": {"1"}}, &out); err != nil {
		return err
	}
	if out.Queue == nil {
		return fmt.Errorf("SABnzbd queue: %w", ErrNotAPI)
	}
	return nil
}

// Categories lists SABnzbd's categories. "*" (SABnzbd's stand-in for "the default category") is left out, since it
// is not a category a job can be filed under by name.
func (c *Client) Categories(ctx context.Context) ([]string, error) {
	var out struct {
		Categories []string `json:"categories"`
	}
	if err := c.get(ctx, url.Values{"mode": {"get_cats"}}, &out); err != nil {
		return nil, err
	}
	cats := make([]string, 0, len(out.Categories))
	for _, cat := range out.Categories {
		if cat = strings.TrimSpace(cat); cat != "" && cat != "*" {
			cats = append(cats, cat)
		}
	}
	return cats, nil
}

// EnsureCategory creates the category when SABnzbd does not have it. SABnzbd compares category names without case
// (it stores them lower-cased), and so does this. It returns ErrUnsupported when SABnzbd refuses or the category is
// still missing afterwards (an NZB-only key, a locked config).
func (c *Client) EnsureCategory(ctx context.Context, name string) error {
	name = strings.TrimSpace(name)
	if name == "" || name == "*" || strings.ContainsAny(name, ",/\\") {
		return fmt.Errorf("SABnzbd: %q is not a usable category name", name)
	}
	has := func() (bool, error) {
		cats, err := c.Categories(ctx)
		if err != nil {
			return false, err
		}
		for _, cat := range cats {
			if strings.EqualFold(cat, name) {
				return true, nil
			}
		}
		return false, nil
	}
	if ok, err := has(); err != nil || ok {
		return err
	}
	err := c.get(ctx, url.Values{"mode": {"set_config"}, "section": {"categories"}, "keyword": {name}, "name": {name}}, nil)
	if err != nil {
		if _, ok := errors.AsType[*Error](err); ok {
			return fmt.Errorf("%w: %v", ErrUnsupported, err)
		}
		return err
	}
	if ok, err := has(); err != nil {
		return err
	} else if !ok {
		return fmt.Errorf("SABnzbd did not create the category %q: %w", name, ErrUnsupported)
	}
	return nil
}

// CompleteDir returns the folder finished jobs move to, as SABnzbd reports it (it may be relative to SABnzbd's home,
// and it is SABnzbd's path, which can differ from Reel's view of the same disk).
func (c *Client) CompleteDir(ctx context.Context) (string, error) {
	var out struct {
		Config struct {
			Misc struct {
				CompleteDir string `json:"complete_dir"`
			} `json:"misc"`
		} `json:"config"`
	}
	if err := c.get(ctx, url.Values{"mode": {"get_config"}, "section": {"misc"}}, &out); err != nil {
		return "", err
	}
	if out.Config.Misc.CompleteDir == "" {
		return "", fmt.Errorf("SABnzbd get_config: no complete_dir in the answer")
	}
	return out.Config.Misc.CompleteDir, nil
}

// addParams are the job options shared by addfile and addurl; empty values are left out so SABnzbd's defaults apply.
func addParams(mode, nzbName, category string, priority Priority) url.Values {
	v := url.Values{"mode": {mode}}
	if nzbName = strings.TrimSpace(nzbName); nzbName != "" {
		v.Set("nzbname", nzbName)
	}
	if category = strings.TrimSpace(category); category != "" {
		v.Set("cat", category)
	}
	if priority != PriorityDefault {
		v.Set("priority", strconv.Itoa(int(priority)))
	}
	return v
}

type addResult struct {
	NzoIDs []string `json:"nzo_ids"`
}

func (r addResult) ids(mode string) ([]string, error) {
	if len(r.NzoIDs) == 0 {
		return nil, fmt.Errorf("SABnzbd %s: no job was added (a duplicate, or not a valid NZB): %w", mode, ErrUnsupported)
	}
	return r.NzoIDs, nil
}

// AddFile uploads an NZB and returns the new job ids. The upload goes as the "name" field with a .nzb file name,
// because SABnzbd picks the handler from the extension.
func (c *Client) AddFile(ctx context.Context, nzb []byte, nzbName, category string, priority Priority) ([]string, error) {
	if len(nzb) == 0 {
		return nil, fmt.Errorf("SABnzbd addfile: the NZB is empty")
	}
	params := addParams("addfile", nzbName, category, priority)
	rawURL, err := c.apiURL(params)
	if err != nil {
		return nil, err
	}

	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	h := textproto.MIMEHeader{}
	h.Set("Content-Disposition", fmt.Sprintf(`form-data; name="name"; filename=%q`, uploadName(nzbName)))
	h.Set("Content-Type", "application/x-nzb")
	part, err := mw.CreatePart(h)
	if err != nil {
		return nil, err
	}
	if _, err := part.Write(nzb); err != nil {
		return nil, err
	}
	if err := mw.Close(); err != nil {
		return nil, err
	}

	ctx, cancel := context.WithTimeout(ctx, uploadTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, rawURL, &body)
	if err != nil {
		return nil, fmt.Errorf("SABnzbd: invalid request URL %q", c.scrub(rawURL))
	}
	req.Header.Set("Content-Type", mw.FormDataContentType())
	var out addResult
	if err := c.do(req, "addfile", &out); err != nil {
		return nil, err
	}
	return out.ids("addfile")
}

// uploadName is a safe "<name>.nzb" for the multipart header: base name only, no quotes or control characters.
func uploadName(nzbName string) string {
	name := strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || r == '"' || r == '\\' || r == '/' {
			return '_'
		}
		return r
	}, strings.TrimSpace(nzbName))
	name = path.Base(name)
	if name == "" || name == "." || name == ".." {
		name = "reel"
	}
	if !strings.HasSuffix(strings.ToLower(name), ".nzb") {
		name += ".nzb"
	}
	return name
}

// AddURL has SABnzbd fetch the NZB itself and returns the new job ids. The URL usually holds an indexer key; it is
// redacted from any error.
func (c *Client) AddURL(ctx context.Context, nzbURL, nzbName, category string, priority Priority) ([]string, error) {
	params := addParams("addurl", nzbName, category, priority)
	params.Set("name", nzbURL)
	var out addResult
	if err := c.get(ctx, params, &out); err != nil {
		return nil, err
	}
	return out.ids("addurl")
}

// Queue is SABnzbd's download queue.
type Queue struct {
	Paused        bool
	SpeedBytes    float64 // bytes per second
	SizeLeftBytes int64
	TimeLeft      time.Duration
	Slots         []QueueSlot
}

// QueueSlot is one job in the queue.
type QueueSlot struct {
	NzoID, Name, Category, Status string
	Percentage                    float64
	SizeBytes, LeftBytes          int64
	TimeLeft                      time.Duration
	// Priority is SABnzbd's label: "Force", "High", "Normal", "Low", "Stop"...
	Priority string
}

// Queue returns the whole queue.
func (c *Client) Queue(ctx context.Context) (Queue, error) {
	var out struct {
		Queue struct {
			Paused   flexBool   `json:"paused"`
			KBPerSec flexFloat  `json:"kbpersec"`
			MBLeft   flexFloat  `json:"mbleft"`
			TimeLeft flexString `json:"timeleft"`
			Slots    []struct {
				NzoID      string     `json:"nzo_id"`
				Filename   string     `json:"filename"`
				Cat        string     `json:"cat"`
				Status     string     `json:"status"`
				Percentage flexFloat  `json:"percentage"`
				MB         flexFloat  `json:"mb"`
				MBLeft     flexFloat  `json:"mbleft"`
				TimeLeft   flexString `json:"timeleft"`
				Priority   flexString `json:"priority"`
			} `json:"slots"`
		} `json:"queue"`
	}
	if err := c.get(ctx, url.Values{"mode": {"queue"}}, &out); err != nil {
		return Queue{}, err
	}
	q := out.Queue
	res := Queue{
		Paused:        bool(q.Paused),
		SpeedBytes:    float64(q.KBPerSec) * 1024,
		SizeLeftBytes: mib(q.MBLeft),
		TimeLeft:      parseTimeLeft(string(q.TimeLeft)),
		Slots:         make([]QueueSlot, 0, len(q.Slots)),
	}
	for _, s := range q.Slots {
		res.Slots = append(res.Slots, QueueSlot{
			NzoID:      s.NzoID,
			Name:       s.Filename,
			Category:   s.Cat,
			Status:     s.Status,
			Percentage: float64(s.Percentage),
			SizeBytes:  mib(s.MB),
			LeftBytes:  mib(s.MBLeft),
			TimeLeft:   parseTimeLeft(string(s.TimeLeft)),
			Priority:   string(s.Priority),
		})
	}
	return res, nil
}

// HistorySlot is one job in the history, including jobs still in post-processing.
type HistorySlot struct {
	// Status is one of Completed, Failed, Queued, Verifying, Repairing, Extracting, Moving, Running, Fetching.
	NzoID, Name, Category, Status, FailMessage string
	// Storage is the final folder of a completed job; Path is the job's working folder.
	Storage, Path string
	Bytes         int64
	// Completed is zero while the job is still in post-processing.
	Completed    time.Time
	DownloadTime time.Duration
	// Stage is what post-processing is doing now (SABnzbd's action_line, such as "Unpacking: 01/02"), or else the
	// last stage it logged ("Unpack").
	Stage string
	// StageLog is what SABnzbd logged per stage, in its order ("Download", "Repair", "Unpack"); a failed job's lines
	// say why it failed when FailMessage only says "Aborted".
	StageLog []Stage
}

// Stage is one stage of a history job's log: its name and the lines SABnzbd wrote (HTML breaks and all).
type Stage struct {
	Name    string
	Actions []string
}

// History returns up to limit history jobs (0: SABnzbd's default), filtered by category when it is not empty.
func (c *Client) History(ctx context.Context, category string, limit int) ([]HistorySlot, error) {
	v := url.Values{"mode": {"history"}}
	if category = strings.TrimSpace(category); category != "" {
		v.Set("category", category)
	}
	if limit > 0 {
		v.Set("limit", strconv.Itoa(limit))
	}
	return c.history(ctx, v)
}

// HistoryByIDs returns the history jobs with these ids; ids SABnzbd does not know are simply absent.
func (c *Client) HistoryByIDs(ctx context.Context, nzoIDs []string) ([]HistorySlot, error) {
	if len(nzoIDs) == 0 {
		return nil, nil
	}
	return c.history(ctx, url.Values{"mode": {"history"}, "nzo_ids": {strings.Join(nzoIDs, ",")}})
}

func (c *Client) history(ctx context.Context, v url.Values) ([]HistorySlot, error) {
	var out struct {
		History struct {
			Slots []struct {
				NzoID        string  `json:"nzo_id"`
				Name         string  `json:"name"`
				Category     string  `json:"category"`
				Status       string  `json:"status"`
				FailMessage  string  `json:"fail_message"`
				Storage      string  `json:"storage"`
				Path         string  `json:"path"`
				Bytes        flexInt `json:"bytes"`
				Completed    flexInt `json:"completed"`
				DownloadTime flexInt `json:"download_time"`
				ActionLine   string  `json:"action_line"`
				StageLog     []struct {
					Name    string   `json:"name"`
					Actions []string `json:"actions"`
				} `json:"stage_log"`
			} `json:"slots"`
		} `json:"history"`
	}
	if err := c.get(ctx, v, &out); err != nil {
		return nil, err
	}
	res := make([]HistorySlot, 0, len(out.History.Slots))
	for _, s := range out.History.Slots {
		h := HistorySlot{
			NzoID:        s.NzoID,
			Name:         s.Name,
			Category:     s.Category,
			Status:       s.Status,
			FailMessage:  s.FailMessage,
			Storage:      s.Storage,
			Path:         s.Path,
			Bytes:        int64(s.Bytes),
			DownloadTime: time.Duration(s.DownloadTime) * time.Second,
			Stage:        strings.TrimSpace(s.ActionLine),
		}
		if s.Completed > 0 {
			h.Completed = time.Unix(int64(s.Completed), 0).UTC()
		}
		if h.Stage == "" && len(s.StageLog) > 0 {
			h.Stage = s.StageLog[len(s.StageLog)-1].Name
		}
		for _, st := range s.StageLog {
			h.StageLog = append(h.StageLog, Stage{Name: st.Name, Actions: st.Actions})
		}
		res = append(res, h)
	}
	return res, nil
}

// DeleteHistory removes a job from the history, and its files when deleteFiles is set.
func (c *Client) DeleteHistory(ctx context.Context, nzoID string, deleteFiles bool) error {
	return c.jobAction(ctx, "history", "delete", nzoID, deleteFiles)
}

// DeleteQueue removes a job from the queue, and what it downloaded so far when deleteFiles is set.
func (c *Client) DeleteQueue(ctx context.Context, nzoID string, deleteFiles bool) error {
	return c.jobAction(ctx, "queue", "delete", nzoID, deleteFiles)
}

// PauseItem pauses one queued job.
func (c *Client) PauseItem(ctx context.Context, nzoID string) error {
	return c.jobAction(ctx, "queue", "pause", nzoID, false)
}

// ResumeItem resumes one paused job.
func (c *Client) ResumeItem(ctx context.Context, nzoID string) error {
	return c.jobAction(ctx, "queue", "resume", nzoID, false)
}

// jobAction runs mode=<mode>&name=<action>&value=<id>. An empty id is refused here: SABnzbd reads value="" or "all" as
// every job.
func (c *Client) jobAction(ctx context.Context, mode, action, nzoID string, deleteFiles bool) error {
	nzoID = strings.TrimSpace(nzoID)
	if nzoID == "" || strings.EqualFold(nzoID, "all") || strings.Contains(nzoID, ",") {
		return fmt.Errorf("SABnzbd %s %s: %q is not a single job id", mode, action, nzoID)
	}
	v := url.Values{"mode": {mode}, "name": {action}, "value": {nzoID}}
	if deleteFiles {
		v.Set("del_files", "1")
	}
	return c.get(ctx, v, nil)
}

// mib converts SABnzbd's MiB figures to bytes.
func mib(v flexFloat) int64 {
	return int64(math.Round(float64(v) * 1024 * 1024))
}

// parseTimeLeft reads "0:12:31" and "1:02:04:35" (days first). Anything else is 0.
func parseTimeLeft(s string) time.Duration {
	parts := strings.Split(strings.TrimSpace(s), ":")
	if len(parts) < 2 || len(parts) > 4 {
		return 0
	}
	units := []time.Duration{time.Second, time.Minute, time.Hour, 24 * time.Hour}
	var d time.Duration
	for i := range parts {
		n, err := strconv.Atoi(parts[len(parts)-1-i])
		if err != nil || n < 0 {
			return 0
		}
		d += time.Duration(n) * units[i]
	}
	return d
}

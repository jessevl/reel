// @file keyframe.go
// @description Where a remux session really starts: the picture is copied, so ffmpeg's -ss lands on the keyframe at or before the position, which can be several seconds earlier than the position asked for. The player must add that time (not the position) to the stream's clock and shift subtitles by it, or they run behind after a seek. KeyframeBefore reads it with ffprobe; a failure falls back to the position itself.
// Used by: session.go (Open sets Session.StartAt from it).
package stream

import (
	"context"
	"fmt"
	"os/exec"
	"strconv"
	"strings"
	"time"
)

// keyframeWindow is how far back from the position ffprobe looks for a keyframe.
const keyframeWindow = 60 * time.Second

// KeyframeBefore is the media time of the last keyframe of the video stream at or before t.
// ok is false when ffprobe is missing or finds none.
func KeyframeBefore(ffprobe, path string, videoStream int, t time.Duration) (time.Duration, bool) {
	if ffprobe == "" {
		ffprobe = "ffprobe"
	}
	from := t - keyframeWindow
	if from < 0 {
		from = 0
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, ffprobe, "-v", "error",
		"-select_streams", strconv.Itoa(videoStream),
		"-read_intervals", fmt.Sprintf("%.3f%%%.3f", from.Seconds(), t.Seconds()+0.001),
		"-show_entries", "packet=pts_time,flags", "-of", "csv=p=0", path).Output()
	if err != nil {
		return 0, false
	}
	return lastKeyframe(string(out), t)
}

// lastKeyframe picks the latest keyframe at or before t from ffprobe's "pts_time,flags" lines.
func lastKeyframe(out string, t time.Duration) (time.Duration, bool) {
	best, found := time.Duration(0), false
	for _, line := range strings.Split(out, "\n") {
		ts, flags, ok := strings.Cut(strings.TrimSpace(line), ",")
		if !ok || !strings.Contains(flags, "K") {
			continue
		}
		sec, err := strconv.ParseFloat(ts, 64)
		if err != nil || sec < 0 {
			continue
		}
		d := time.Duration(sec * float64(time.Second))
		if d <= t+time.Millisecond && (!found || d > best) {
			best, found = d, true
		}
	}
	return best, found
}

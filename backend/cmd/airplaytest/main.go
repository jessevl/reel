// @file main.go
// @description A bench tool for the AirPlay client: pair with a TV, or make it play an address while printing every event the TV sends. For finding out what a TV model or tvOS version does, without the app around it. Credentials are read from and written to a file (they contain the pairing's secret key; keep the file private).
// Used by: developers, by hand: `go run ./cmd/airplaytest find`, `... pair 192.168.1.20:7000 tv.creds`, then `... play 192.168.1.20:7000 tv.creds http://server/stream.m3u8`.
package main

import (
	"bufio"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"net/netip"
	"os"
	"sort"
	"strings"
	"time"

	"reel/internal/airplay"
)

func main() {
	start := flag.Duration("start", 0, "where to start playing")
	run := flag.Duration("for", 40*time.Second, "how long to keep the session")
	pauseAt := flag.Duration("pause-at", 0, "pause after this long (0 = never)")
	resumeAt := flag.Duration("resume-at", 0, "resume after this long (0 = never)")
	seekAt := flag.Duration("seek-at", 0, "after this long, play again from -seek-to (0 = never)")
	seekTo := flag.Duration("seek-to", 0, "where -seek-at jumps to")
	rawAt := flag.Duration("cmd-at", 0, "after this long, send -cmd (0 = never)")
	rawCmd := flag.String("cmd", "", "a raw play-queue command as JSON, for finding out what a TV understands")
	quiet := flag.Bool("quiet", false, "leave out the frequent buffer notifications")
	flag.Usage = func() {
		fmt.Fprintln(os.Stderr, "usage: airplaytest find [network/prefix ...]\n       airplaytest [flags] pair <host:port> <creds-file>\n       airplaytest [flags] play <host:port> <creds-file> <url>")
		flag.PrintDefaults()
	}
	flag.Parse()
	args := flag.Args()
	if len(args) >= 1 && args[0] == "find" {
		var sweep []netip.Prefix
		for _, a := range args[1:] {
			p, err := netip.ParsePrefix(a)
			check(err)
			sweep = append(sweep, p)
		}
		for _, f := range airplay.Find(context.Background(), 3*time.Second, sweep) {
			fmt.Printf("%-24s %-14s %-22s %s code=%v\n", f.Name, f.Model, f.Address, f.DeviceID, f.NeedsCode)
		}
		return
	}
	if len(args) < 3 {
		flag.Usage()
		os.Exit(2)
	}
	ctx := context.Background()
	switch args[0] {
	case "pair":
		p, err := airplay.StartPairing(ctx, args[1])
		check(err)
		fmt.Print("Code on the TV: ")
		pin, _ := bufio.NewReader(os.Stdin).ReadString('\n')
		creds, err := p.Finish(strings.TrimSpace(pin), "Reel")
		check(err)
		check(os.WriteFile(args[2], []byte(creds.String()+"\n"), 0o600))
		fmt.Println("Paired; credentials saved to", args[2])
	case "play":
		if len(args) < 4 {
			flag.Usage()
			os.Exit(2)
		}
		raw, err := os.ReadFile(args[2])
		check(err)
		creds, err := airplay.ParseCredentials(string(raw))
		check(err)
		t0 := time.Now()
		stamp := func() string { return fmt.Sprintf("t+%5.1fs", time.Since(t0).Seconds()) }
		s, err := airplay.Dial(ctx, args[1], creds, airplay.DialOptions{OnEvent: func(ev airplay.Event) {
			if *quiet && (ev.Name == "loadedTimeRangesChanged" || ev.Type == "updateInfo") {
				return
			}
			fmt.Println(stamp(), "event", brief(ev.Data, 0))
		}})
		check(err)
		fmt.Println(stamp(), "session open")
		check(s.Play(args[3], *start))
		fmt.Println(stamp(), "play sent")
		tick := time.NewTicker(5 * time.Second)
		end := time.After(*run)
		var pause, resume, seek, rawC <-chan time.Time
		if *seekAt > 0 {
			seek = time.After(*seekAt)
		}
		if *rawAt > 0 {
			rawC = time.After(*rawAt)
		}
		if *pauseAt > 0 {
			pause = time.After(*pauseAt)
		}
		if *resumeAt > 0 {
			resume = time.After(*resumeAt)
		}
		for {
			select {
			case <-tick.C:
				p := s.Playback()
				fmt.Printf("%s state=%s position=%.1fs duration=%.1fs rate=%.1f %s\n", stamp(), p.State, p.Now().Seconds(), p.Duration.Seconds(), p.Rate, p.Error)
			case <-pause:
				fmt.Println(stamp(), "pause:", s.SetRate(0))
			case <-resume:
				fmt.Println(stamp(), "resume:", s.SetRate(1))
			case <-seek:
				fmt.Println(stamp(), "play again from", *seekTo, ":", s.Play(args[3], *seekTo))
			case <-rawC:
				// One command, or a list sent four seconds apart.
				var cmds []map[string]any
				if json.Unmarshal([]byte(*rawCmd), &cmds) != nil {
					var one map[string]any
					check(json.Unmarshal([]byte(*rawCmd), &one))
					cmds = []map[string]any{one}
				}
				go func() {
					for _, cmd := range cmds {
						out, err := s.Command(cmd)
						text, _ := json.Marshal(cmd)
						fmt.Println(stamp(), "command", string(text), "->", brief(out, 0), err)
						time.Sleep(4 * time.Second)
					}
				}()
			case <-s.Done():
				fmt.Println(stamp(), "the TV ended the session")
				return
			case <-end:
				s.Close()
				fmt.Println(stamp(), "closed")
				return
			}
		}
	default:
		flag.Usage()
		os.Exit(2)
	}
}

func check(err error) {
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

// brief prints an event compactly: byte strings and long lists as sizes.
func brief(v any, depth int) string {
	switch x := v.(type) {
	case map[string]any:
		keys := make([]string, 0, len(x))
		for k := range x {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		parts := make([]string, 0, len(keys))
		for _, k := range keys {
			parts = append(parts, k+":"+brief(x[k], depth+1))
		}
		return "{" + strings.Join(parts, " ") + "}"
	case []any:
		if len(x) > 3 || depth > 3 {
			return fmt.Sprintf("[%d items]", len(x))
		}
		parts := make([]string, len(x))
		for i, item := range x {
			parts[i] = brief(item, depth+1)
		}
		return "[" + strings.Join(parts, " ") + "]"
	case []byte:
		return fmt.Sprintf("<%d bytes>", len(x))
	}
	return fmt.Sprint(v)
}

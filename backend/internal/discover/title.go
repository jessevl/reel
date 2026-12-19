// @file title.go
// @description What the title page reads from TMDB beside the library's own rows: the videos (YouTube trailers,
// teasers, clips and featurettes; played only when a person presses play, in YouTube's privacy-enhanced embed), the
// whole cast, the crew worth a person page (directors, creators, writers, producers) and a film's collection.
// Used by: discover.go (preview), person.go (Often works with reads the same crew jobs).
package discover

import (
	"sort"

	"reel/internal/library"
	"reel/internal/tmdb"
)

// Video is one of a title's YouTube videos.
type Video struct {
	Key       string `json:"key"`
	Name      string `json:"name"`
	Type      string `json:"type"`
	Official  bool   `json:"official"`
	Published string `json:"published_at"`
}

// CrewMember is someone behind the camera with a person page.
type CrewMember struct {
	ID      int    `json:"id"`
	Name    string `json:"name"`
	Job     string `json:"job"`
	Picture string `json:"picture"`
}

// CollectionRef names a film's collection.
type CollectionRef struct {
	ID   int    `json:"id"`
	Name string `json:"name"`
}

// videoRank orders the kinds of video: trailers, then teasers, clips and featurettes. Other kinds are left out.
var videoRank = map[string]int{"Trailer": 0, "Teaser": 1, "Clip": 2, "Featurette": 3}

// videosOf keeps YouTube videos of the four kinds, trailers first, official before fan uploads, newest first.
func videosOf(videos []tmdb.Video) []Video {
	type ranked struct {
		v    tmdb.Video
		rank int
	}
	var list []ranked
	seen := map[string]bool{}
	for _, v := range videos {
		r, ok := videoRank[v.Type]
		if v.Site != "YouTube" || !ok || v.Key == "" || seen[v.Key] {
			continue
		}
		seen[v.Key] = true
		list = append(list, ranked{v, r})
	}
	sort.SliceStable(list, func(i, j int) bool {
		a, b := list[i], list[j]
		if a.rank != b.rank {
			return a.rank < b.rank
		}
		if a.v.Official != b.v.Official {
			return a.v.Official
		}
		return a.v.PublishedAt > b.v.PublishedAt
	})
	out := make([]Video, 0, len(list))
	for _, r := range list {
		out = append(out, Video{Key: r.v.Key, Name: r.v.Name, Type: r.v.Type, Official: r.v.Official, Published: r.v.PublishedAt})
		if len(out) == 24 {
			break
		}
	}
	return out
}

// castOf is the whole cast in billing order (one line per person and role).
func castOf(cr tmdb.Credits) []library.Person {
	out := make([]library.Person, 0, len(cr.Cast))
	for _, c := range cr.Cast {
		out = append(out, library.Person{ID: c.ID, Name: c.Name, Character: c.Character, Picture: c.ProfilePath})
	}
	return out
}

// crewJobs are the jobs the title page names, in the order it names them.
var crewJobs = map[string]int{"Creator": 0, "Director": 1, "Screenplay": 2, "Writer": 3, "Novel": 4, "Story": 5, "Producer": 6, "Original Music Composer": 7, "Director of Photography": 8}

// crewOf lists the series' creators, then directors, writers and producers, each person once per job.
func crewOf(cr tmdb.Credits, creators []tmdb.Creator) []CrewMember {
	out := []CrewMember{}
	seen := map[string]bool{}
	add := func(id int, name, job, pic string) {
		key := name + "|" + job
		if id <= 0 || seen[key] {
			return
		}
		seen[key] = true
		out = append(out, CrewMember{ID: id, Name: name, Job: job, Picture: pic})
	}
	for _, c := range creators {
		add(c.ID, c.Name, "Creator", c.ProfilePath)
	}
	jobs := make([]tmdb.Crew, 0, len(cr.Crew))
	for _, c := range cr.Crew {
		if _, ok := crewJobs[c.Job]; ok {
			jobs = append(jobs, c)
		}
	}
	sort.SliceStable(jobs, func(i, j int) bool { return crewJobs[jobs[i].Job] < crewJobs[jobs[j].Job] })
	for _, c := range jobs {
		add(c.ID, c.Name, c.Job, c.ProfilePath)
		if len(out) == 24 {
			break
		}
	}
	return out
}

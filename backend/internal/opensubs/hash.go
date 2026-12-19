// @file hash.go
// @description The OpenSubtitles file hash: the file size plus the first and last 64 KiB read as little-endian uint64
// words, summed with wrap-around, as 16 hex digits. It identifies a video file exactly, which beats any name match.
// Files under 128 KiB have no hash (the reference implementation refuses them too).
// Used by: the subtitle fetcher (Query.MovieHash).
package opensubs

import (
	"encoding/binary"
	"fmt"
	"io"
)

const hashChunk = 64 << 10

// Hash computes the OpenSubtitles hash of a file of the given size.
func Hash(r io.ReadSeeker, size int64) (string, error) {
	if size < 2*hashChunk {
		return "", fmt.Errorf("opensubs: hash: file of %d bytes is under 128 KiB", size)
	}
	sum := uint64(size)
	buf := make([]byte, hashChunk)
	for _, off := range []int64{0, size - hashChunk} {
		if _, err := r.Seek(off, io.SeekStart); err != nil {
			return "", fmt.Errorf("opensubs: hash: seek: %w", err)
		}
		if _, err := io.ReadFull(r, buf); err != nil {
			return "", fmt.Errorf("opensubs: hash: read: %w", err)
		}
		for i := 0; i < hashChunk; i += 8 {
			sum += binary.LittleEndian.Uint64(buf[i:])
		}
	}
	return fmt.Sprintf("%016x", sum), nil
}

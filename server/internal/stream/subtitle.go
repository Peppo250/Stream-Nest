package stream

import (
	"bufio"
	"fmt"
	"io"
	"regexp"
	"strings"
)

// srtTimestampRe matches SRT's comma-based timestamp format so we can
// rewrite it to VTT's dot-based format. Everything else about SRT and VTT
// cue structure is close enough that no other rewriting is needed.
var srtTimestampRe = regexp.MustCompile(`(\d{2}:\d{2}:\d{2}),(\d{3})`)

// ConvertSRTtoVTT reads SRT-formatted subtitle content and writes an
// equivalent WebVTT stream, which is the only format browsers' native
// <track> element supports.
func ConvertSRTtoVTT(r io.Reader, w io.Writer) error {
	if _, err := fmt.Fprintln(w, "WEBVTT"); err != nil {
		return err
	}
	if _, err := fmt.Fprintln(w); err != nil {
		return err
	}

	scanner := bufio.NewScanner(r)
	for scanner.Scan() {
		line := scanner.Text()
		line = srtTimestampRe.ReplaceAllString(line, "$1.$2")
		if _, err := fmt.Fprintln(w, line); err != nil {
			return err
		}
	}
	return scanner.Err()
}

// isSubtitleExt reports whether path looks like a subtitle file we know
// how to serve (used to decide whether ServeHTTP should convert on the fly).
func isSubtitleExt(path string) bool {
	lower := strings.ToLower(path)
	return strings.HasSuffix(lower, ".srt")
}

package audio

import (
	"math"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

type LyricLine struct {
	Time        float64
	Text        string
	Translation string
}

var lrcTimeRe = regexp.MustCompile(`\[(\d{1,3}):(\d{2})(?:\.(\d{1,3}))?\]`)

// ParseLRC parses LRC lyric timestamps into a sorted slice of LyricLine.
func ParseLRC(lrc string) []LyricLine {
	var out []LyricLine
	for _, rawLine := range strings.Split(lrc, "\n") {
		matches := lrcTimeRe.FindAllStringSubmatch(rawLine, -1)
		if len(matches) == 0 {
			continue
		}
		text := strings.TrimSpace(lrcTimeRe.ReplaceAllString(rawLine, ""))
		if text == "" {
			continue
		}
		for _, m := range matches {
			mins, _ := strconv.Atoi(m[1])
			secs, _ := strconv.Atoi(m[2])
			ms := 0
			if len(m) > 3 && m[3] != "" {
				msStr := m[3]
				switch len(msStr) {
				case 1:
					msStr += "00"
				case 2:
					msStr += "0"
				}
				ms, _ = strconv.Atoi(msStr[:3])
			}
			t := float64(mins*60+secs) + float64(ms)/1000.0
			out = append(out, LyricLine{Time: t, Text: text})
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Time < out[j].Time })
	return out
}

// ParseBilingualLRC merges dual-timestamp lines or an optional translated LRC.
func ParseBilingualLRC(lrc, translated string) []LyricLine {
	raw := ParseLRC(lrc)
	var merged []LyricLine
	for _, item := range raw {
		if len(merged) > 0 {
			prev := &merged[len(merged)-1]
			if math.Abs(item.Time-prev.Time) < 0.15 && prev.Translation == "" && item.Text != prev.Text {
				prev.Translation = item.Text
				continue
			}
		}
		merged = append(merged, item)
	}
	if strings.TrimSpace(translated) != "" {
		for _, tl := range ParseLRC(translated) {
			bestIdx := -1
			bestDiff := 0.45
			for i := range merged {
				if d := math.Abs(merged[i].Time - tl.Time); d <= bestDiff {
					bestDiff = d
					bestIdx = i
				}
			}
			if bestIdx >= 0 && tl.Text != merged[bestIdx].Text {
				merged[bestIdx].Translation = tl.Text
			}
		}
	}
	return merged
}

// ActiveLyric returns the current active lyric line index and karaoke progress [0..1].
func ActiveLyric(lines []LyricLine, posSec float64) (idx int, line LyricLine, progress float32) {
	idx = -1
	for i := range lines {
		if posSec >= lines[i].Time-0.2 {
			idx = i
		} else {
			break
		}
	}
	if idx < 0 {
		return -1, LyricLine{}, 0
	}
	line = lines[idx]
	duration := 4.0
	if idx+1 < len(lines) {
		if d := lines[idx+1].Time - line.Time; d > 0.2 {
			duration = d
		}
	}
	if posSec >= line.Time {
		p := (posSec - line.Time) / duration
		if p < 0 {
			p = 0
		} else if p > 1 {
			p = 1
		}
		progress = float32(p)
	}
	return idx, line, progress
}

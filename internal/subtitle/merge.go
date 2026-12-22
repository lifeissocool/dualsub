package subtitle

import (
	"sort"
	"strings"
)

func Merge(primary, secondary []Cue) []Cue {
	return MergeStyled(primary, secondary, DefaultStyle())
}

func MergeStyled(primary, secondary []Cue, style Style) []Cue {
	style = style.Normalize()
	available := append([]Cue(nil), secondary...)
	merged := make([]Cue, 0, len(primary)+len(secondary))

	for _, main := range primary {
		item := Cue{StartMs: main.StartMs, EndMs: main.EndMs, PrimaryText: main.Text}
		match := -1
		for i, sec := range available {
			diff := main.StartMs - sec.StartMs
			if diff < 0 {
				diff = -diff
			}
			if diff <= 1000 {
				match = i
				break
			}
		}
		if match >= 0 {
			item.SecondaryText = available[match].Text
			if available[match].EndMs > item.EndMs {
				item.EndMs = available[match].EndMs
			}
			available = append(available[:match], available[match+1:]...)
		}
		item.Text = joinCueText(item, style)
		merged = append(merged, item)
	}
	for _, sec := range available {
		item := Cue{StartMs: sec.StartMs, EndMs: sec.EndMs, SecondaryText: sec.Text}
		item.Text = joinCueText(item, style)
		merged = append(merged, item)
	}
	sort.SliceStable(merged, func(i, j int) bool {
		if merged[i].StartMs == merged[j].StartMs {
			return merged[i].EndMs < merged[j].EndMs
		}
		return merged[i].StartMs < merged[j].StartMs
	})
	return merged
}

func joinCueText(c Cue, style Style) string {
	parts := cueParts(c, style)
	lines := make([]string, 0, len(parts))
	for _, part := range parts {
		lines = append(lines, part.text)
	}
	return strings.Join(lines, "\n")
}

func StyleSingle(cues []Cue) []Cue {
	out := make([]Cue, 0, len(cues))
	for _, c := range cues {
		c.PrimaryText = c.Text
		out = append(out, c)
	}
	return out
}

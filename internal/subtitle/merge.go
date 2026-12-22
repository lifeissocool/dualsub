package subtitle

import "sort"

func Merge(primary, secondary []Cue) []Cue {
	available := append([]Cue(nil), secondary...)
	merged := make([]Cue, 0, len(primary)+len(secondary))

	for _, main := range primary {
		item := main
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
			item.Text = main.Text + "\n" + available[match].Text
			available = append(available[:match], available[match+1:]...)
		}
		merged = append(merged, item)
	}
	merged = append(merged, available...)
	sort.SliceStable(merged, func(i, j int) bool {
		if merged[i].StartMs == merged[j].StartMs {
			return merged[i].EndMs < merged[j].EndMs
		}
		return merged[i].StartMs < merged[j].StartMs
	})
	return merged
}

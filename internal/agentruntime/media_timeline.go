package agentruntime

import (
	"cmp"
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/oschina/mothx/internal/tools"
)

const (
	changeToleranceMicros = 250_000
	maxTimelineCues       = 12
)

type soundEdge struct {
	pts  int64
	kind string
}

func (scan *soundScan) micros(sample int64) int64 {
	return int64(math.Round(scan.seconds(sample) * 1e6))
}

func (scan *soundScan) edges() []soundEdge {
	var edges []soundEdge
	for _, span := range scan.sound {
		if span.first > scan.decoded.first {
			edges = append(edges, soundEdge{scan.micros(span.first), "starts"})
		}
		if span.stop < scan.decoded.stop {
			edges = append(edges, soundEdge{scan.micros(span.stop), "ends"})
		}
	}
	return edges
}

type timelineMatch struct {
	visual, audio int
	distance      int64
}

func nearbyChanges(changes []sceneChange, edges []soundEdge, first, stop int64) []timelineMatch {
	var candidates []timelineMatch
	left := 0
	for visual, change := range changes {
		if change.pts < first || change.pts >= stop {
			continue
		}
		for left < len(edges) && edges[left].pts < change.pts-changeToleranceMicros {
			left++
		}
		for audio := left; audio < len(edges) && edges[audio].pts <= change.pts+changeToleranceMicros; audio++ {
			delta := change.pts - edges[audio].pts
			candidates = append(candidates, timelineMatch{visual, audio, max(delta, -delta)})
		}
	}
	slices.SortStableFunc(candidates, func(one, two timelineMatch) int {
		if order := cmp.Compare(one.distance, two.distance); order != 0 {
			return order
		}
		return cmp.Compare(changes[two.visual].diff, changes[one.visual].diff)
	})
	return candidates
}

func mediaTimeline(scenes *sceneScan, sound *soundScan, label string) tools.ToolResult {
	first, stop := sound.micros(sound.decoded.first), sound.micros(sound.decoded.stop)
	edges := sound.edges()
	changes := scenes.changes
	usedVideo, usedAudio := make([]bool, len(changes)), make([]bool, len(edges))
	var matches []timelineMatch
	for _, match := range nearbyChanges(changes, edges, first, stop) {
		if !usedVideo[match.visual] && !usedAudio[match.audio] {
			matches = append(matches, match)
			usedVideo[match.visual], usedAudio[match.audio] = true, true
		}
	}
	var text strings.Builder
	fmt.Fprintf(&text, "Video [%.6f,%.6f)s (frames: %d, visual changes: %d). ", float64(scenes.first)/1e6, float64(scenes.stop)/1e6, scenes.frames, len(changes))
	fmt.Fprintf(&text, "%s decoded [%.6f,%.6f)s (sound ranges: %d). ", label, float64(first)/1e6, float64(stop)/1e6, len(sound.sound))
	fmt.Fprintf(&text, "Nearby pairs within %d ms: %d (closest first).", changeToleranceMicros/1000, len(matches))
	shown := min(len(matches), maxTimelineCues)
	for _, match := range matches[:shown] {
		frame, edge := changes[match.visual].pts, edges[match.audio]
		from := max(first, min(frame, edge.pts)-500_000)
		until := min(stop, max(frame, edge.pts)+500_000)
		fmt.Fprintf(&text, "\n- Video %.6fs; sound %s ~%.6fs; listen [%.6f,%.6f)s.", float64(frame)/1e6, edge.kind, float64(edge.pts)/1e6, float64(from)/1e6, float64(until)/1e6)
	}
	var other []string
	for visual, audio := 0, 0; shown < maxTimelineCues && (visual < len(changes) || audio < len(edges)); {
		if audio == len(edges) || visual < len(changes) && changes[visual].pts <= edges[audio].pts {
			visual++
			if usedVideo[visual-1] {
				continue
			}
			other = append(other, fmt.Sprintf("video %.6fs", float64(changes[visual-1].pts)/1e6))
		} else {
			audio++
			if usedAudio[audio-1] {
				continue
			}
			edge := edges[audio-1]
			other = append(other, fmt.Sprintf("sound %s ~%.6fs", edge.kind, float64(edge.pts)/1e6))
		}
		shown++
	}
	if len(other) > 0 {
		fmt.Fprintf(&text, "\nOther changes: %s.", strings.Join(other, ", "))
	}
	if shown < len(changes)+len(edges)-len(matches) {
		text.WriteString(" More changes omitted; narrow the interval.")
	}
	text.WriteString("\nUse mediaMode=video starting at a frame time and mediaMode=audio with the same track/channel. Timing alone does not establish a cause or identify speech.")
	return tools.NewTextToolResult(text.String())
}

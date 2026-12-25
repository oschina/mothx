package agentruntime

import (
	"bufio"
	"bytes"
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/oschina/mothx/internal/tools"
)

const (
	maxSceneFrames  = tools.MaxSceneScanSeconds * 120
	maxSceneMarks   = 12
	minSceneDiffPct = 15
)

type sceneChange struct {
	pts  int64
	diff float64
}

type sceneScan struct {
	first, stop int64
	frames      int
	changes     []sceneChange
}

func sceneScanOptions(first, stop int64) string {
	filter := fmt.Sprintf(`settb=AVTB,trim=end_pts=%d,scale=w='min(160,iw)':h='min(160,ih)':force_original_aspect_ratio=decrease:flags=area,format=rgb24,scdet,trim=start_pts=%d,metadata=mode=print:key=lavfi.scd.mafd:file='pipe\:1'`, stop, first)
	return fmt.Sprintf(` -map 0:V:0 -vf "%s" -frames:v %d -fps_mode passthrough`, filter, maxSceneFrames+1)
}

func parseSceneScan(output []byte, first, stop int64) (*sceneScan, error) {
	scan := &sceneScan{first: first, stop: stop}
	previous := int64(-1)
	lines := bufio.NewScanner(bytes.NewReader(output))
	for lines.Scan() {
		if scan.frames >= maxSceneFrames {
			return nil, fmt.Errorf("scene scan exceeds %d frames; request a shorter interval", maxSceneFrames)
		}
		header := lines.Text()
		pts, ok := framePTS(header)
		if !ok || !strings.HasPrefix(header, "frame:"+strconv.Itoa(scan.frames)+" ") || pts < first || pts >= stop || pts <= previous || !lines.Scan() {
			return nil, fmt.Errorf("invalid or incomplete scene timestamps")
		}
		raw, found := strings.CutPrefix(lines.Text(), "lavfi.scd.mafd=")
		diff, err := strconv.ParseFloat(raw, 64)
		if !found || err != nil || math.IsNaN(diff) || diff < 0 || diff > 100 {
			return nil, fmt.Errorf("invalid scene difference score")
		}
		scan.frames++
		previous = pts
		if diff >= minSceneDiffPct {
			scan.changes = append(scan.changes, sceneChange{pts, diff})
		}
	}
	if lines.Err() != nil || scan.frames == 0 {
		return nil, fmt.Errorf("no usable scene data; check FFmpeg scdet support or request a shorter video interval")
	}
	return scan, nil
}

func (scan *sceneScan) result() tools.ToolResult {
	marks := scan.changes
	if len(marks) > maxSceneMarks {
		var peaks [maxSceneMarks]sceneChange
		for _, change := range marks {
			peak := &peaks[(change.pts-scan.first)*maxSceneMarks/(scan.stop-scan.first)]
			if change.diff > peak.diff {
				*peak = change
			}
		}
		marks = nil
		for _, peak := range peaks {
			if peak.diff > 0 {
				marks = append(marks, peak)
			}
		}
	}
	var text strings.Builder
	fmt.Fprintf(&text, "Scanned %d frames in [%.6f,%.6f)s. ", scan.frames, float64(scan.first)/1e6, float64(scan.stop)/1e6)
	if len(marks) == 0 {
		text.WriteString("No strong visual changes detected. ")
	} else {
		if len(marks) < len(scan.changes) {
			fmt.Fprintf(&text, "Showing %d of %d candidates (strongest per occupied time bin); narrow the range for more. ", len(marks), len(scan.changes))
		}
		var times []string
		for _, mark := range marks {
			times = append(times, fmt.Sprintf("%.6f", float64(mark.pts)/1e6))
		}
		fmt.Fprintf(&text, "Candidate change times (seconds): %s. Use mediaMode=video starting at a listed time to inspect the frame. ", strings.Join(times, ", "))
	}
	text.WriteString("Motion and flashes can trigger changes; fades and small changes may be missed.")
	return tools.NewTextToolResult(text.String())
}

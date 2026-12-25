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
	audioWindowsPerSecond = 50
	maxFullAudioWindows   = tools.MaxSilenceScanSeconds * audioWindowsPerSecond
	maxAudioWindows       = maxFullAudioWindows + 1
	minSoundDBFS          = -45
	maxSoundRanges        = 12
)

type audioSpan struct {
	first, stop int64
}

type soundScan struct {
	start, end float64
	rate       int
	decoded    audioSpan
	sound      []audioSpan
}

func audioWindowSize(rate int) int {
	return (rate + audioWindowsPerSecond - 1) / audioWindowsPerSecond
}

func soundScanOptions(filter string, track, rate, pipe int) string {
	filter += fmt.Sprintf(`,asetnsamples=n=%d:p=0,asettb=1/sr,ametadata=mode=delete,astats=metadata=1:reset=1:measure_perchannel=none:measure_overall=Peak_level+Number_of_samples,ametadata=mode=print:file='pipe\:%d'`, audioWindowSize(rate), pipe)
	return fmt.Sprintf(` -map 0:a:%d -af "%s" -frames:a %d`, track, filter, maxAudioWindows+1)
}

func audioWindowStats(lines *bufio.Scanner) (float64, int64, bool) {
	if !lines.Scan() {
		return 0, 0, false
	}
	peakLine := lines.Text()
	if !lines.Scan() {
		return 0, 0, false
	}
	sampleLine := lines.Text()
	const samplesKey = "lavfi.astats.Overall.Number_of_samples="
	if strings.HasPrefix(peakLine, samplesKey) {
		peakLine, sampleLine = sampleLine, peakLine
	}
	peakText, hasPeak := strings.CutPrefix(peakLine, "lavfi.astats.Overall.Peak_level=")
	sampleText, hasSamples := strings.CutPrefix(sampleLine, samplesKey)
	peak, peakErr := strconv.ParseFloat(peakText, 64)
	samples, sampleErr := strconv.ParseInt(strings.TrimSuffix(sampleText, ".000000"), 10, 64)
	return peak, samples, hasPeak && hasSamples && peakErr == nil && !math.IsNaN(peak) && !math.IsInf(peak, 1) && sampleErr == nil
}

func parseSoundScan(output []byte, start, end float64, rate int) (*soundScan, error) {
	window := audioWindowSize(rate)
	first := int64(math.Round(start * float64(rate)))
	stop := int64(math.Round(end * float64(rate)))
	subMillisecond := int64((rate - 1) / 1000)
	onClock := func(pts, expected int64) bool {
		return pts >= expected-subMillisecond && pts <= expected+subMillisecond
	}
	var decoded audioSpan
	var sound []audioSpan
	lines := bufio.NewScanner(bytes.NewReader(output))
	frames := 0
	for lines.Scan() {
		if frames >= maxAudioWindows {
			return nil, fmt.Errorf("too many audio windows; request a shorter interval")
		}
		header := lines.Text()
		pts, ok := framePTS(header)
		if !ok || !strings.HasPrefix(header, "frame:"+strconv.Itoa(frames)+" ") || pts < 0 || pts < first-1 || pts >= stop {
			return nil, fmt.Errorf("invalid audio timestamps")
		}
		expected := decoded.first + int64(frames)*int64(window)
		if frames > 0 && (!onClock(pts, decoded.stop) || !onClock(pts, expected)) {
			return nil, fmt.Errorf("invalid or discontinuous audio timestamps")
		}
		peak, samples, ok := audioWindowStats(lines)
		if !ok || samples <= 0 || samples > int64(window) || pts+samples > stop+1 || pts+samples <= decoded.stop {
			return nil, fmt.Errorf("invalid or incomplete audio window statistics")
		}
		if frames == 0 {
			decoded.first = pts
		}
		frames++
		decoded.stop = pts + samples
		if peak < minSoundDBFS {
			continue
		}
		last := len(sound) - 1
		if last >= 0 && (pts-sound[last].stop)*2 < int64(rate) {
			sound[last].stop = decoded.stop
		} else {
			sound = append(sound, audioSpan{pts, decoded.stop})
		}
	}
	if frames == 0 || lines.Err() != nil {
		return nil, fmt.Errorf("no usable audio windows; check the track, FFmpeg astats support or request a shorter interval")
	}
	return &soundScan{start: start, end: end, rate: rate, decoded: decoded, sound: sound}, nil
}

func (scan *soundScan) seconds(sample int64) float64 {
	return max(scan.start, min(scan.end, float64(sample)/float64(scan.rate)))
}

func (scan *soundScan) result(label string) tools.ToolResult {
	seconds := scan.seconds
	var text strings.Builder
	fmt.Fprintf(&text, "%s, decoded [%.6f,%.6f)s. Approximate ranges in seconds (peak >= %d dBFS, ~20ms windows, pauses under 0.5s joined):", label, seconds(scan.decoded.first), seconds(scan.decoded.stop), minSoundDBFS)
	cursor, shown := scan.decoded.first, 0
	for _, span := range scan.sound {
		if cursor < span.first {
			fmt.Fprintf(&text, " quiet [%.6f,%.6f);", seconds(cursor), seconds(span.first))
		}
		cursor = span.first
		for cursor < span.stop && shown < maxSoundRanges {
			until := min(span.stop, cursor+tools.MaxAudioClipSeconds*int64(scan.rate))
			fmt.Fprintf(&text, " sound [%.6f,%.6f);", seconds(cursor), seconds(until))
			cursor = until
			shown++
		}
		if cursor < span.stop {
			fmt.Fprintf(&text, " more sound ranges omitted; resume the scan at %.6fs.", seconds(cursor))
			cursor = scan.decoded.stop
			break
		}
	}
	if cursor < scan.decoded.stop {
		fmt.Fprintf(&text, " quiet [%.6f,%.6f);", seconds(cursor), seconds(scan.decoded.stop))
	}
	text.WriteString(" Use mediaMode=audio with the same track/channel to listen. Noise can register as sound; quiet speech may be missed.")
	return tools.NewTextToolResult(text.String())
}

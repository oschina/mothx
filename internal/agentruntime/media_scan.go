package agentruntime

import (
	"context"
	"crypto/sha256"
	"fmt"
	"math"

	"github.com/oschina/mothx/internal/tools"
)

func (access *mediaAccess) scan(ctx context.Context, data []byte, source [sha256.Size]byte, info mediaInfo, request mediaRequest, start, end float64) (tools.ToolResult, error) {
	first, stop := int64(math.Round(start*1e6)), int64(math.Round(end*1e6))
	if first >= stop {
		return tools.ToolResult{}, fmt.Errorf("empty scan interval")
	}
	var videoKey, audioKey mediaCacheKey
	var scenes *sceneScan
	var sound *soundScan
	var filter, label string
	var rate int
	if request.Mode != "silence" {
		videoKey = mediaCacheKey{source: source, options: fmt.Sprintf("scenes:%d:%d", first, stop)}
		cached, _ := access.cache.lookup(videoKey)
		scenes = cached.scenes
	}
	if request.Mode != "scenes" {
		track := info.audioTracks[request.Track]
		if track.rate <= 0 {
			return tools.ToolResult{}, fmt.Errorf("source sample rate unknown; cannot scan for silence")
		}
		rate = track.rate
		var err error
		filter, label, err = request.audioSelection(start, end, track)
		if err != nil {
			return tools.ToolResult{}, err
		}
		audioKey = mediaCacheKey{source: source, options: fmt.Sprintf("silence:%d:%s", request.Track, filter)}
		cached, _ := access.cache.lookup(audioKey)
		sound = cached.sound
	}
	needVideo := request.Mode != "silence" && scenes == nil
	needAudio := request.Mode != "scenes" && sound == nil
	if needVideo || needAudio {
		var videoOptions, audioOptions string
		if needVideo {
			videoOptions = sceneScanOptions(first, stop)
		}
		if needAudio {
			pipe := 1
			if needVideo {
				pipe = 2
			}
			audioOptions = soundScanOptions(filter, request.Track, rate, pipe)
		}
		visualData, soundData, err := access.scanStreams(ctx, data, start, videoOptions, audioOptions)
		if err != nil {
			return tools.ToolResult{}, err
		}
		if needVideo {
			scenes, err = parseSceneScan(visualData, first, stop)
			if err != nil {
				return tools.ToolResult{}, err
			}
		}
		if needAudio {
			sound, err = parseSoundScan(soundData, start, end, rate)
			if err != nil {
				return tools.ToolResult{}, err
			}
		}
		if err := ctx.Err(); err != nil {
			return tools.ToolResult{}, err
		}
		if needVideo {
			access.cache.insert(cachedMedia{key: videoKey, scenes: scenes})
		}
		if needAudio {
			access.cache.insert(cachedMedia{key: audioKey, sound: sound})
		}
	}
	switch request.Mode {
	case "scenes":
		return scenes.result(), nil
	case "silence":
		return sound.result(label), nil
	default:
		return mediaTimeline(scenes, sound, label), nil
	}
}

func (access *mediaAccess) scanStreams(ctx context.Context, data []byte, start float64, videoOptions, audioOptions string) ([]byte, []byte, error) {
	const videoLimit, audioLimit = 2 << 20, 3 << 20
	command := mediaDecodeFrom(start) + " -xerror"
	joint := videoOptions != "" && audioOptions != ""
	cost := 1
	if joint {
		cost = 2
		command += " -v quiet"
	}
	if access.decodesLeft < cost {
		return nil, nil, fmt.Errorf("media decode budget exhausted for this run (need %d)", cost)
	}
	command += videoOptions + audioOptions + " -threads 1 -f null pipe:1"
	access.decodesLeft -= cost
	if joint {
		audio := &mediaOutput{limit: audioLimit}
		video := access.processor.runWithDiagnostics(ctx, command, data, videoLimit, audio)
		if err := ctx.Err(); err != nil {
			return nil, nil, err
		}
		if audio.overflow || len(video) == 0 || audio.data.Len() == 0 {
			return nil, nil, fmt.Errorf("incomplete joint scan; check that both streams cover the interval, narrow it or use mediaMode=scenes or silence separately")
		}
		return video, audio.data.Bytes(), nil
	}
	if videoOptions != "" {
		output := access.processor.run(ctx, command, data, videoLimit)
		return output, nil, ctx.Err()
	}
	output := access.processor.run(ctx, command, data, audioLimit)
	return nil, output, ctx.Err()
}

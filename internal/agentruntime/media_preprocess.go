package agentruntime

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"image/jpeg"
	"io"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/oschina/mothx/internal/provider"
	"github.com/oschina/mothx/internal/sandbox"
)

const (
	mediaInput        = " -v error -max_alloc 67108864 -protocol_whitelist pipe,cache -read_ahead_limit -1 -format_whitelist mov,mp4,m4a,3gp,3g2,mj2,matroska,webm,ogg,wav,mp3,flac,aac,amr,avi -threads 1"
	mediaSeekablePipe = "cache:pipe:0"
	mediaProbe        = "exec /usr/bin/env -i /usr/bin/ffprobe" + mediaInput + " -show_entries format=format_name,duration:stream=codec_type,codec_name,width,height,sample_rate,channels:stream_disposition=attached_pic -of json " + mediaSeekablePipe
	mediaDecode       = "exec /usr/bin/env -i /usr/bin/ffmpeg -nostdin -filter_threads 1" + mediaInput
	mediaFrames       = mediaDecode + " -skip_frame nokey -i " + mediaSeekablePipe + " -map 0:V:0 -an -vf 'scale=384:216:force_original_aspect_ratio=decrease,pad=384:216:(ow-iw)/2:(oh-ih)/2,tile=2x2' -frames:v 1 -threads 1 -c:v mjpeg -f image2pipe pipe:1"
	mediaAudio        = mediaDecode + " -i " + mediaSeekablePipe + " -map 0:a:0 -vn -t 180 -ac 1 -ar 16000 -c:a pcm_s16le -f s16le pipe:1"
	mediaPreroll      = 2.0
	pcmBytesPerSecond = 16000 * 2
)

func mediaDecodeFrom(start float64) string {
	command := mediaDecode
	if start > mediaPreroll {
		command += fmt.Sprintf(" -copyts -start_at_zero -ss %.6f -noaccurate_seek", start-mediaPreroll)
	}
	return command + " -i " + mediaSeekablePipe
}

type mediaOutput struct {
	data     bytes.Buffer
	limit    int
	overflow bool
}

func (output *mediaOutput) Write(data []byte) (int, error) {
	if len(data) > output.limit-output.data.Len() {
		output.overflow = true
		return 0, io.ErrShortWrite
	}
	return output.data.Write(data)
}

type mediaProcessor struct {
	backend   sandbox.CommandStarter
	workDir   string
	remaining int
}

func mediaBackend(backend sandbox.Sandbox) sandbox.CommandStarter {
	if backend == nil || backend.Level() == sandbox.LevelNone || sandbox.Hosted(backend) {
		return nil
	}
	caps := sandbox.Capabilities(backend)
	if caps == nil || !caps.StdinPipe || caps.Platform != "linux" || caps.Target != "local" {
		return nil
	}
	starter, _ := backend.(sandbox.CommandStarter)
	return starter
}

func (processor *mediaProcessor) run(ctx context.Context, command string, input []byte, limit int) []byte {
	return processor.runWithDiagnostics(ctx, command, input, limit, io.Discard)
}

func (processor *mediaProcessor) runWithDiagnostics(ctx context.Context, command string, input []byte, limit int, diagnostics io.Writer) []byte {
	if ctx.Err() != nil {
		return nil
	}
	output := &mediaOutput{limit: limit}
	opts := sandbox.ExecOpts{WorkDir: processor.workDir, Stdin: bytes.NewReader(input), Timeout: 10 * time.Second}
	process, err := processor.backend.StartCommand(ctx, "/bin/sh", command, opts, output, diagnostics)
	if err != nil {
		return nil
	}
	code, err := process.Wait()
	if err != nil || code != 0 || output.overflow || ctx.Err() != nil {
		return nil
	}
	return output.data.Bytes()
}

func pcmWAV(pcm []byte, rate, channels int) []byte {
	data := make([]byte, 44+len(pcm))
	copy(data, "RIFF")
	binary.LittleEndian.PutUint32(data[4:], uint32(len(data)-8))
	copy(data[8:], "WAVEfmt ")
	binary.LittleEndian.PutUint32(data[16:], 16)
	binary.LittleEndian.PutUint16(data[20:], 1)
	binary.LittleEndian.PutUint16(data[22:], uint16(channels))
	binary.LittleEndian.PutUint32(data[24:], uint32(rate))
	binary.LittleEndian.PutUint32(data[28:], uint32(rate*channels*2))
	binary.LittleEndian.PutUint16(data[32:], uint16(channels*2))
	binary.LittleEndian.PutUint16(data[34:], 16)
	copy(data[36:], "data")
	binary.LittleEndian.PutUint32(data[40:], uint32(len(pcm)))
	copy(data[44:], pcm)
	return data
}

type audioTrack struct {
	codec          string
	rate, channels int
}

type mediaInfo struct {
	durationSeconds   float64
	durationEstimated bool
	videoCodec        string
	width, height     int
	audioTracks       []audioTrack
}

func (info mediaInfo) durationText(format string) string {
	if info.durationSeconds <= 0 {
		return "unknown"
	}
	text := fmt.Sprintf(format, info.durationSeconds)
	if info.durationEstimated {
		return "estimated " + text
	}
	return text
}

func (processor *mediaProcessor) probe(ctx context.Context, data []byte) (mediaInfo, bool) {
	if processor.backend == nil || processor.remaining <= 0 {
		return mediaInfo{}, false
	}
	processor.remaining--
	return parseMediaInfo(processor.run(ctx, mediaProbe, data, 32<<10))
}

func parseMediaInfo(data []byte) (mediaInfo, bool) {
	var probe struct {
		Format struct {
			Name     string `json:"format_name"`
			Duration string
		}
		Streams []struct {
			Type          string `json:"codec_type"`
			Codec         string `json:"codec_name"`
			SampleRate    string `json:"sample_rate"`
			Channels      int
			Width, Height int
			Disposition   struct {
				AttachedPic int `json:"attached_pic"`
			}
		}
	}
	var info mediaInfo
	if json.Unmarshal(data, &probe) != nil {
		return info, false
	}
	if seconds, err := strconv.ParseFloat(probe.Format.Duration, 64); err == nil && seconds > 0 && !math.IsInf(seconds, 0) {
		info.durationSeconds = seconds
		switch probe.Format.Name {
		case "aac", "mp3", "amr":
			info.durationEstimated = true
		}
	}
	for _, stream := range probe.Streams {
		switch stream.Type {
		case "video":
			if stream.Disposition.AttachedPic != 0 {
				continue
			}
			if stream.Width <= 0 || stream.Height <= 0 || stream.Width > 8192 || stream.Height > 8192 || stream.Width*stream.Height > 16_000_000 {
				return mediaInfo{}, false
			}
			if info.videoCodec == "" {
				info.videoCodec, info.width, info.height = stream.Codec, stream.Width, stream.Height
			}
		case "audio":
			rate, err := strconv.Atoi(stream.SampleRate)
			if err != nil || rate < 0 || rate > 768000 {
				rate = 0
			}
			if stream.Channels < 0 || stream.Channels > 64 {
				return mediaInfo{}, false
			}
			info.audioTracks = append(info.audioTracks, audioTrack{codec: stream.Codec, rate: rate, channels: stream.Channels})
		}
	}
	return info, info.videoCodec != "" || len(info.audioTracks) > 0 && info.audioTracks[0].codec != ""
}

func (processor *mediaProcessor) convert(ctx context.Context, data []byte, kind AttachmentKind, model *provider.Model, limits *provider.MediaLimits) ([]provider.ContentBlock, string) {
	info, ok := processor.probe(ctx, data)
	if !ok {
		return nil, ""
	}
	var blocks []provider.ContentBlock
	notes := []string{"source duration: " + info.durationText("%.2f seconds"), fmt.Sprintf("source audio tracks: %d", len(info.audioTracks))}
	if info.videoCodec != "" {
		notes = append(notes, fmt.Sprintf("source video: %s %dx%d", info.videoCodec, info.width, info.height))
	}
	if kind == AttachmentVideo && info.videoCodec != "" && model.SupportsInput("image") {
		frame := processor.run(ctx, mediaFrames, data, 1<<20)
		if config, err := jpeg.DecodeConfig(bytes.NewReader(frame)); err == nil && config.Width == 768 && config.Height == 432 && limits.Reserve(int64(len(frame))) {
			blocks = append(blocks, provider.ContentBlock{Type: "image", Image: &provider.ImageContent{
				Data: base64.StdEncoding.EncodeToString(frame), MimeType: "image/jpeg", Width: config.Width, Height: config.Height, Bytes: len(frame),
			}})
			notes = append(notes, "preview only: first up to four encoding keyframes in reading order, not representative of the full video")
		}
	}
	if len(info.audioTracks) > 0 && info.audioTracks[0].codec != "" && model.SupportsInput("audio") {
		pcm := processor.run(ctx, mediaAudio, data, 180*pcmBytesPerSecond)
		if len(pcm)%2 == 0 {
			var sent int
			for len(pcm) > 0 {
				length := min(len(pcm), 60*pcmBytesPerSecond)
				if !limits.Reserve(int64(length + 44)) {
					break
				}
				blocks = append(blocks, mediaContentBlock(InputResource{Kind: AttachmentAudio, MediaType: "audio/wav"}, pcmWAV(pcm[:length], 16000, 1)))
				pcm = pcm[length:]
				sent += length
			}
			if sent > 0 {
				notes = append(notes, fmt.Sprintf("first audio track (%s): first %.2f seconds as sequential mono WAV segments (up to 60 seconds each)", info.audioTracks[0].codec, float64(sent)/pcmBytesPerSecond))
			}
		}
	}
	return blocks, strings.Join(notes, "; ")
}

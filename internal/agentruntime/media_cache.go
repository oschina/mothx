package agentruntime

import (
	"crypto/sha256"
	"encoding/json"
	"slices"

	"github.com/oschina/mothx/internal/imageproc"
	"github.com/oschina/mothx/internal/tools"
)

const (
	mediaCacheBytes   = 8 << 20
	mediaCacheEntries = 16
)

type mediaCacheKey struct {
	source  [sha256.Size]byte
	options string
}

type cachedMedia struct {
	key                       mediaCacheKey
	result                    tools.ToolResult
	scenes                    *sceneScan
	sound                     *soundScan
	encodedBytes, outputBytes int
}

type mediaCache struct {
	probes  map[[sha256.Size]byte]mediaInfo
	entries []cachedMedia
	bytes   int
}

func mediaResultKey(source [sha256.Size]byte, request mediaRequest, policy imageproc.Policy, start, end float64) (mediaCacheKey, error) {
	request.Path = ""
	request.Start, request.End = &start, &end
	options, err := json.Marshal(struct {
		Request mediaRequest
		Policy  imageproc.Policy
	}{request, policy})
	return mediaCacheKey{source: source, options: string(options)}, err
}

func cloneMediaResult(result tools.ToolResult) tools.ToolResult {
	result.Contents = slices.Clone(result.Contents)
	for index := range result.Contents {
		block := &result.Contents[index]
		if block.Image != nil {
			image := *block.Image
			block.Image = &image
		}
		if block.Audio != nil {
			audio := *block.Audio
			block.Audio = &audio
		}
	}
	return result
}

func (cache *mediaCache) lookup(key mediaCacheKey) (cachedMedia, bool) {
	for index, entry := range cache.entries {
		if entry.key == key {
			copy(cache.entries[index:], cache.entries[index+1:])
			cache.entries[len(cache.entries)-1] = entry
			return entry, true
		}
	}
	return cachedMedia{}, false
}

func (cache *mediaCache) store(key mediaCacheKey, result tools.ToolResult, outputBytes int) {
	if outputBytes <= 0 {
		return
	}
	cache.insert(cachedMedia{key: key, result: cloneMediaResult(result), outputBytes: outputBytes})
}

func (cache *mediaCache) insert(entry cachedMedia) {
	size := len(entry.result.Text) + len(entry.key.options)
	if entry.scenes != nil {
		size += cap(entry.scenes.changes) * 16
	}
	if entry.sound != nil {
		size += cap(entry.sound.sound) * 16
	}
	for _, block := range entry.result.Contents {
		if block.Image != nil {
			size += len(block.Image.Data)
		}
		if block.Audio != nil {
			size += len(block.Audio.Data)
		}
	}
	if size > mediaCacheBytes {
		return
	}
	for len(cache.entries) >= mediaCacheEntries || cache.bytes+size > mediaCacheBytes {
		cache.bytes -= cache.entries[0].encodedBytes
		cache.entries = slices.Delete(cache.entries, 0, 1)
	}
	entry.encodedBytes = size
	cache.entries = append(cache.entries, entry)
	cache.bytes += size
}

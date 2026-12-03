package desktop

import (
	"bytes"
	"fmt"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"os"

	"github.com/egoist/mygo/ui"
)

const (
	nativeMaxImageBytes  = 16 << 20
	nativeMaxImagePixels = 16 << 20
)

// readBoundedFile enforces the limit on bytes actually read, not on an earlier
// stat that a concurrently growing file can invalidate.
func readBoundedFile(path string, limit int64) ([]byte, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > limit {
		return nil, fmt.Errorf("file exceeds %d bytes", limit)
	}
	return data, nil
}

func decodeBoundedImage(data []byte) (ui.ImageSource, error) {
	if len(data) == 0 {
		return nil, fmt.Errorf("empty image")
	}
	if len(data) > nativeMaxImageBytes {
		return nil, fmt.Errorf("image exceeds %d bytes", nativeMaxImageBytes)
	}
	// Validate dimensions before full decoding so a compressed image cannot
	// force an unbounded allocation inside the decoder.
	config, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	if config.Width <= 0 || config.Height <= 0 || int64(config.Width)*int64(config.Height) > nativeMaxImagePixels {
		return nil, fmt.Errorf("image dimensions exceed the %d-pixel budget", nativeMaxImagePixels)
	}
	return ui.DecodeImage(data)
}

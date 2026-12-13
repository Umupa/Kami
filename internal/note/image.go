package note

import (
	"bytes"
	"errors"
	"image"
	"image/png"

	_ "golang.org/x/image/tiff"
)

// ClipboardPNG bounds decompression before decoding a provider's TIFF.
// A PNG is already in the desired format and needs no round trip.
func ClipboardPNG(raw []byte) ([]byte, error) {
	cfg, format, err := image.DecodeConfig(bytes.NewReader(raw))
	if err != nil {
		return nil, err
	}
	if cfg.Width <= 0 || cfg.Height <= 0 || cfg.Width > 32_000_000/cfg.Height {
		return nil, ErrImageTooLarge
	}
	if format == "png" {
		if len(raw) > MaxImage {
			return nil, ErrImageTooLarge
		}
		return raw, nil
	}
	if format != "tiff" {
		return nil, errors.New("unsupported clipboard image")
	}
	img, _, err := image.Decode(bytes.NewReader(raw))
	if err != nil {
		return nil, err
	}
	var dst bytes.Buffer
	encoder := png.Encoder{CompressionLevel: png.BestSpeed}
	if err := encoder.Encode(&dst, img); err != nil {
		return nil, err
	}
	if dst.Len() > MaxImage {
		return nil, ErrImageTooLarge
	}
	return dst.Bytes(), nil
}

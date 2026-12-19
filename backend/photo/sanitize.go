// Package photo validates and normalizes uploaded aquarium photos.
package photo

import (
	"bytes"
	"errors"
	"image"
	"image/jpeg"
	"image/png"
	"io"

	_ "golang.org/x/image/webp" // Register the WebP decoder.
)

const (
	MaxUploadBytes = 10_000_000
	MaxPixels      = 24_000_000
)

var (
	ErrTooLarge   = errors.New("image exceeds the upload limit")
	ErrDimensions = errors.New("image dimensions exceed the limit")
	ErrInvalid    = errors.New("expected a valid JPEG, PNG, or WebP image")
)

type Image struct {
	Data        []byte
	ContentType string
}

// Sanitize decodes an upload and encodes its pixels into a new JPEG or PNG.
func Sanitize(src io.Reader) (Image, error) {
	data, err := io.ReadAll(io.LimitReader(src, MaxUploadBytes+1))
	if err != nil {
		return Image{}, err
	}
	if len(data) > MaxUploadBytes {
		return Image{}, ErrTooLarge
	}

	config, format, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || (format != "jpeg" && format != "png" && format != "webp") {
		return Image{}, ErrInvalid
	}
	if !validDimensions(config.Width, config.Height) {
		return Image{}, ErrDimensions
	}

	pixels, decodedFormat, err := image.Decode(bytes.NewReader(data))
	if err != nil || decodedFormat != format {
		return Image{}, ErrInvalid
	}
	bounds := pixels.Bounds()
	if bounds.Dx() != config.Width || bounds.Dy() != config.Height {
		return Image{}, ErrInvalid
	}

	if orientation := exifOrientation(data, format); orientation != 1 {
		pixels = orientedImage{Image: pixels, orientation: orientation}
	}

	var sanitized bytes.Buffer
	var contentType string
	if format == "jpeg" {
		contentType = "image/jpeg"
		err = jpeg.Encode(&sanitized, pixels, &jpeg.Options{Quality: 90})
	} else {
		contentType = "image/png"
		err = png.Encode(&sanitized, pixels)
	}
	if err != nil {
		return Image{}, err
	}
	return Image{Data: sanitized.Bytes(), ContentType: contentType}, nil
}

func validDimensions(width, height int) bool {
	return width > 0 && height > 0 && width <= MaxPixels/height
}

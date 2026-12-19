package photo

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/color"
	"image/jpeg"
	"testing"
)

func TestOrientationCoordinates(t *testing.T) {
	source := &image.Gray{Pix: []byte{1, 2, 3, 4, 5, 6}, Stride: 2, Rect: image.Rect(0, 0, 2, 3)}
	cases := [][]byte{
		{1, 2, 3, 4, 5, 6}, {2, 1, 4, 3, 6, 5}, {6, 5, 4, 3, 2, 1}, {5, 6, 3, 4, 1, 2},
		{1, 3, 5, 2, 4, 6}, {5, 3, 1, 6, 4, 2}, {6, 4, 2, 5, 3, 1}, {2, 4, 6, 1, 3, 5},
	}
	for index, want := range cases {
		picture := orientedImage{Image: source, orientation: uint16(index + 1)}
		var got []byte
		for y := 0; y < picture.Bounds().Dy(); y++ {
			for x := 0; x < picture.Bounds().Dx(); x++ {
				got = append(got, picture.At(x, y).(color.Gray).Y)
			}
		}
		if !bytes.Equal(got, want) {
			t.Errorf("orientation %d: got %v, want %v", index+1, got, want)
		}
	}
}

func TestSanitizeAppliesJPEGOrientation(t *testing.T) {
	var original bytes.Buffer
	if err := jpeg.Encode(&original, image.NewGray(image.Rect(0, 0, 2, 3)), nil); err != nil {
		t.Fatal(err)
	}
	tiff := []byte{'I', 'I', 42, 0, 8, 0, 0, 0, 1, 0, 0x12, 1, 3, 0, 1, 0, 0, 0, 6, 0, 0, 0, 0, 0, 0, 0}
	payload := append(bytes.Clone(exifHeader), tiff...)
	jpegHeader := []byte{0xff, 0xd8, 0xff, 0xe1, 0, 0}
	binary.BigEndian.PutUint16(jpegHeader[4:], uint16(len(payload)+2))
	input := append(append(jpegHeader, payload...), original.Bytes()[2:]...)
	sanitized, err := Sanitize(bytes.NewReader(input))
	if err != nil {
		t.Fatal(err)
	}
	config, err := jpeg.DecodeConfig(bytes.NewReader(sanitized.Data))
	if err != nil || config.Width != 3 || config.Height != 2 || bytes.Contains(sanitized.Data, exifHeader) {
		t.Fatalf("expected rotated pixels without EXIF, got %+v, %v", config, err)
	}
	for length := 0; length < 22; length++ {
		if got := tiffOrientation(tiff[:length]); got != 1 {
			t.Fatalf("truncated EXIF returned orientation %d", got)
		}
	}
}

func TestOrientationMetadataContainers(t *testing.T) {
	tiff := []byte{'M', 'M', 0, 42, 0, 0, 0, 8, 0, 1, 1, 0x12, 0, 3, 0, 0, 0, 1, 0, 8, 0, 0}
	pngChunk := append(make([]byte, 8), 0, 0, 0, byte(len(tiff)), 'e', 'X', 'I', 'f')
	pngChunk = append(append(pngChunk, tiff...), 0, 0, 0, 0)
	webpChunk := append(make([]byte, 12), 'E', 'X', 'I', 'F', byte(len(tiff)), 0, 0, 0)
	webpChunk = append(webpChunk, tiff...)
	if got := exifOrientation(pngChunk, "png"); got != 8 {
		t.Errorf("PNG EXIF orientation = %d, want 8", got)
	}
	if got := exifOrientation(webpChunk, "webp"); got != 8 {
		t.Errorf("WebP EXIF orientation = %d, want 8", got)
	}
}

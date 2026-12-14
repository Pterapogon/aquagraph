package photo

import (
	"bytes"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"hash/crc32"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"testing"
)

func TestSanitize(t *testing.T) {
	pixels := image.NewNRGBA(image.Rect(0, 0, 2, 2))
	pixels.SetNRGBA(1, 1, color.NRGBA{R: 20, G: 40, B: 60, A: 127})
	var jpegFile, pngFile bytes.Buffer
	if err := jpeg.Encode(&jpegFile, pixels, nil); err != nil {
		t.Fatal(err)
	}
	if err := png.Encode(&pngFile, pixels); err != nil {
		t.Fatal(err)
	}
	webp, err := base64.StdEncoding.DecodeString("UklGRh4AAABXRUJQVlA4TBEAAAAvAUAAEAdQlFKUp3+BiOh/AAA=")
	if err != nil {
		t.Fatal(err)
	}
	exif := []byte("Exif\x00\x00test metadata")
	withEXIF := append([]byte{0xff, 0xd8, 0xff, 0xe1, 0, byte(len(exif) + 2)}, exif...)
	withEXIF = append(withEXIF, jpegFile.Bytes()[2:]...)

	for _, tc := range []struct {
		name        string
		data        []byte
		contentType string
	}{
		{"JPEG with EXIF", withEXIF, "image/jpeg"},
		{"PNG", pngFile.Bytes(), "image/png"},
		{"WebP", webp, "image/png"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := Sanitize(bytes.NewReader(tc.data))
			if err != nil {
				t.Fatal(err)
			}
			if got.ContentType != tc.contentType || bytes.Contains(got.Data, exif) {
				t.Fatal("unexpected output content type or retained EXIF")
			}
			picture, format, err := image.Decode(bytes.NewReader(got.Data))
			if err != nil || "image/"+format != tc.contentType || picture.Bounds().Size() != (image.Point{X: 2, Y: 2}) {
				t.Fatalf("unexpected sanitized image: format %q, error %v", format, err)
			}
			if tc.contentType == "image/png" {
				_, _, _, alpha := picture.At(1, 1).RGBA()
				if alpha != 127*257 {
					t.Fatalf("PNG transparency changed: got alpha %d", alpha)
				}
			}
		})
	}
}

func TestRejectInvalidPhoto(t *testing.T) {
	var pngFile bytes.Buffer
	if err := png.Encode(&pngFile, image.NewGray(image.Rect(0, 0, 2, 2))); err != nil {
		t.Fatal(err)
	}
	oversizedDimensions := bytes.Clone(pngFile.Bytes())
	binary.BigEndian.PutUint32(oversizedDimensions[16:20], 6000)
	binary.BigEndian.PutUint32(oversizedDimensions[20:24], 6000)
	binary.BigEndian.PutUint32(oversizedDimensions[29:33], crc32.ChecksumIEEE(oversizedDimensions[12:29]))

	for _, tc := range []struct {
		name string
		data []byte
		want error
	}{
		{"unrecognized content", []byte("<svg/>"), ErrInvalid},
		{"truncated PNG", pngFile.Bytes()[:33], ErrInvalid},
		{"over upload limit", make([]byte, MaxUploadBytes+1), ErrTooLarge},
		{"over pixel limit", oversizedDimensions, ErrDimensions},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := Sanitize(bytes.NewReader(tc.data)); !errors.Is(err, tc.want) {
				t.Fatalf("got %v, want %v", err, tc.want)
			}
		})
	}
}

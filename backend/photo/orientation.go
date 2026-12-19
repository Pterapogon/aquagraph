package photo

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/color"
)

var exifHeader = []byte("Exif\x00\x00")

func exifOrientation(data []byte, format string) uint16 {
	switch format {
	case "jpeg":
		for offset := 2; offset+4 <= len(data) && data[offset] == 0xff; {
			marker := data[offset+1]
			if marker == 0xff {
				offset++
				continue
			}
			if marker == 0xda || marker == 0xd9 {
				break
			}
			size := int(binary.BigEndian.Uint16(data[offset+2:]))
			if size < 2 || size > len(data)-offset-2 {
				break
			}
			payload := data[offset+4 : offset+2+size]
			if marker == 0xe1 && bytes.HasPrefix(payload, exifHeader) {
				return tiffOrientation(payload[len(exifHeader):])
			}
			offset += 2 + size
		}
	case "png", "webp":
		offset := 8
		if format == "webp" {
			offset = 12
		}
		for offset+8 <= len(data) {
			header := data[offset : offset+8]
			offset += 8
			var size uint32
			var padding int
			var isEXIF bool
			if format == "png" {
				size = binary.BigEndian.Uint32(header[:4])
				isEXIF = string(header[4:]) == "eXIf"
				padding = 4 // Chunk CRC.
			} else {
				size = binary.LittleEndian.Uint32(header[4:])
				isEXIF = string(header[:4]) == "EXIF"
				padding = int(size % 2)
			}
			if uint64(size)+uint64(padding) > uint64(len(data)-offset) {
				break
			}
			if isEXIF {
				payload, _ := bytes.CutPrefix(data[offset:offset+int(size)], exifHeader)
				return tiffOrientation(payload)
			}
			offset += int(size) + padding
		}
	}
	return 1
}

func tiffOrientation(data []byte) uint16 {
	if len(data) < 8 {
		return 1
	}
	var order binary.ByteOrder
	switch string(data[:2]) {
	case "II":
		order = binary.LittleEndian
	case "MM":
		order = binary.BigEndian
	default:
		return 1
	}
	if order.Uint16(data[2:]) != 42 {
		return 1
	}
	offset := order.Uint32(data[4:])
	if offset < 8 || uint64(offset)+2 > uint64(len(data)) {
		return 1
	}
	directory := data[int(offset):]
	count := int(order.Uint16(directory))
	directory = directory[2:]
	if count > len(directory)/12 {
		return 1
	}
	for i := 0; i < count; i++ {
		entry := directory[i*12 : i*12+12]
		if order.Uint16(entry) != 0x0112 || order.Uint16(entry[2:]) != 3 || order.Uint32(entry[4:]) != 1 {
			continue
		}
		if value := order.Uint16(entry[8:]); value >= 1 && value <= 8 {
			return value
		}
	}
	return 1
}

// An image view remaps coordinates without allocating a second pixel buffer.
type orientedImage struct {
	image.Image
	orientation uint16
}

func (img orientedImage) Bounds() image.Rectangle {
	size := img.Image.Bounds().Size()
	if img.orientation >= 5 {
		size.X, size.Y = size.Y, size.X
	}
	return image.Rectangle{Max: size}
}

func (img orientedImage) At(x, y int) color.Color {
	bounds := img.Image.Bounds()
	width, height := bounds.Dx(), bounds.Dy()
	switch img.orientation {
	case 2:
		x = width - 1 - x
	case 3:
		x, y = width-1-x, height-1-y
	case 4:
		y = height - 1 - y
	case 5:
		x, y = y, x
	case 6:
		x, y = y, height-1-x
	case 7:
		x, y = width-1-y, height-1-x
	case 8:
		x, y = width-1-y, x
	}
	return img.Image.At(x+bounds.Min.X, y+bounds.Min.Y)
}

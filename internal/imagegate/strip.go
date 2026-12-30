// Package imagegate strips metadata without recompressing photographic data.
package imagegate

import (
	"bytes"
	"compress/zlib"
	"encoding/binary"
	"errors"
	"hash/crc32"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"io"
)

var damaged = errors.New("unsupported or damaged image")

func Strip(data []byte) ([]byte, error) {
	var clean []byte
	var pixels bytes.Buffer
	switch {
	case bytes.HasPrefix(data, []byte("\x89PNG\r\n\x1a\n")):
		clean = stripPNG(data, &pixels)
	case bytes.HasPrefix(data, []byte("\xff\xd8")):
		clean = stripJPEG(data)
	}
	if clean == nil {
		return nil, damaged
	}
	cfg, _, err := image.DecodeConfig(bytes.NewReader(clean))
	if err != nil || cfg.Width <= 0 || cfg.Height <= 0 || cfg.Width > 80_000_000/cfg.Height {
		return nil, damaged
	}
	if _, _, err := image.Decode(bytes.NewReader(clean)); err != nil {
		return nil, damaged
	}
	// image/png validates scanlines but permits trailing IDAT chunks. Read
	// the same bounded stream through a ByteReader to detect unused bytes.
	if pixels.Len() != 0 {
		z, err := zlib.NewReader(&pixels)
		if err != nil {
			return nil, damaged
		}
		_, err = io.Copy(io.Discard, z)
		if z.Close() != nil || err != nil || pixels.Len() != 0 {
			return nil, damaged
		}
	}
	return clean, nil
}

func stripPNG(data []byte, pixels *bytes.Buffer) []byte {
	out := bytes.Clone(data[:8])
	data = data[8:]
	var previous string
	for len(data) >= 12 {
		size := int(binary.BigEndian.Uint32(data))
		if size < 0 || size > len(data)-12 || crc32.ChecksumIEEE(data[4:8+size]) != binary.BigEndian.Uint32(data[8+size:]) {
			return nil
		}
		chunk := data[:12+size]
		kind := string(chunk[4:8])
		switch kind {
		case "IDAT":
			if pixels.Len() != 0 && previous != "IDAT" {
				return nil
			}
			pixels.Write(chunk[8 : 8+size])
			out = append(out, chunk...)
		case "IHDR", "PLTE", "tRNS":
			out = append(out, chunk...)
		case "IEND":
			if size != 0 {
				return nil
			}
			return append(out, chunk...)
		default:
			if chunk[4] < 'a' || chunk[4] > 'z' {
				return nil
			}
		}
		previous = kind
		data = data[len(chunk):]
	}
	return nil
}

func stripJPEG(data []byte) []byte {
	out := bytes.Clone(data[:2])
	data = data[2:]
	var frame jpegFrame
	var scanned bool
	for len(data) >= 2 && data[0] == 0xff {
		marker := data[1]
		if marker == 0xff {
			data = data[1:]
			continue
		}
		if marker == 0xd9 {
			if !scanned || !frame.complete() {
				return nil
			}
			return append(out, data[:2]...)
		}
		if len(data) < 4 {
			return nil
		}
		end := 2 + int(binary.BigEndian.Uint16(data[2:]))
		if end < 4 || end > len(data) {
			return nil
		}
		switch marker {
		case 0xda:
			// image/jpeg tolerates extra bytes before a marker. Only retain
			// entropy bytes consumed by the expected number of image blocks.
			n := frame.scan(data[4:end], data[end:])
			if n <= 0 {
				return nil
			}
			end += n
			scanned = true
			out = append(out, data[:end]...)
		case 0xc0, 0xc1, 0xc2, 0xc4, 0xdb, 0xdd:
			if !frame.segment(marker, data[4:end]) {
				return nil
			}
			scanned = false
			out = append(out, data[:end]...)
		default:
			if marker != 0xfe && (marker < 0xe0 || marker > 0xef) {
				return nil
			}
		}
		data = data[end:]
	}
	return nil
}

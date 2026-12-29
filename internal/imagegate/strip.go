// Package imagegate strips metadata without recompressing photographic data.
package imagegate

import (
	"bytes"
	"encoding/binary"
	"errors"
	"hash/crc32"
	"image"
	_ "image/jpeg"
	_ "image/png"
)

var damaged = errors.New("unsupported or damaged image")

func Strip(data []byte) ([]byte, error) {
	var clean []byte
	switch {
	case bytes.HasPrefix(data, []byte("\x89PNG\r\n\x1a\n")):
		clean = stripPNG(data)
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
	return clean, nil
}

func stripPNG(data []byte) []byte {
	out := bytes.Clone(data[:8])
	data = data[8:]
	for len(data) >= 12 {
		size := int(binary.BigEndian.Uint32(data))
		if size < 0 || size > len(data)-12 || crc32.ChecksumIEEE(data[4:8+size]) != binary.BigEndian.Uint32(data[8+size:]) {
			return nil
		}
		chunk := data[:12+size]
		switch string(chunk[4:8]) {
		case "IHDR", "PLTE", "tRNS", "IDAT":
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
		data = data[len(chunk):]
	}
	return nil
}

func stripJPEG(data []byte) []byte {
	out := bytes.Clone(data[:2])
	data = data[2:]
	for len(data) >= 2 && data[0] == 0xff {
		marker := data[1]
		if marker == 0xff {
			data = data[1:]
			continue
		}
		if marker == 0xd9 {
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
			// Escaped bytes and restart markers belong to this scan. Resume
			// parsing segments after it, including between progressive scans.
			for end+1 < len(data) {
				if data[end] != 0xff {
					end++
					continue
				}
				if next := data[end+1]; next != 0 && (next < 0xd0 || next > 0xd7) {
					break
				}
				end += 2
			}
			out = append(out, data[:end]...)
		case 0xc0, 0xc1, 0xc2, 0xc4, 0xdb, 0xdd:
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

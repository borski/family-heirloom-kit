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
	var color, depth byte
	var palette int
	var transparency, started bool
	for len(data) >= 12 {
		size := int(binary.BigEndian.Uint32(data))
		if size < 0 || size > len(data)-12 || crc32.ChecksumIEEE(data[4:8+size]) != binary.BigEndian.Uint32(data[8+size:]) {
			return nil
		}
		chunk := data[:12+size]
		kind := string(chunk[4:8])
		if (previous == "") != (kind == "IHDR") {
			return nil
		}
		switch kind {
		case "acTL", "fcTL", "fdAT":
			// An animation isn't a still plate. Never silently discard frames.
			return nil
		case "IHDR":
			if size != 13 {
				return nil
			}
			depth, color = chunk[16], chunk[17]
		case "PLTE":
			if started || palette != 0 || transparency || color != 2 && color != 3 && color != 6 ||
				size < 3 || size > 768 || size%3 != 0 {
				return nil
			}
			palette = size / 3
			if color == 3 && palette > 1<<depth {
				return nil
			}
		case "tRNS":
			if started || transparency || !(color == 0 && size == 2 || color == 2 && size == 6 ||
				color == 3 && size >= 1 && size <= palette) {
				return nil
			}
			transparency = true
		case "IDAT":
			if color == 3 && palette == 0 || started && previous != "IDAT" {
				return nil
			}
			started = true
			pixels.Write(chunk[8 : 8+size])
		case "IEND":
			if size != 0 || !started {
				return nil
			}
			return append(out, chunk...)
		default:
			if chunk[4] < 'a' || chunk[4] > 'z' {
				return nil
			}
			for _, c := range chunk[5:8] {
				if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z') {
					return nil
				}
			}
			chunk = nil
		}
		out = append(out, chunk...)
		previous = kind
		data = data[12+size:]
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

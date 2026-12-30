package imagegate

import (
	"bytes"
	"encoding/binary"
	"hash/crc32"
	"image"
	"image/jpeg"
	"image/png"
	"testing"
)

func TestStrip(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 4, 4))
	var p, j bytes.Buffer
	if err := png.Encode(&p, img); err != nil {
		t.Fatal(err)
	}
	if err := jpeg.Encode(&j, img, nil); err != nil {
		t.Fatal(err)
	}
	chunk := []byte("\x00\x00\x00\x03eXIfGPS")
	chunk = binary.BigEndian.AppendUint32(chunk, crc32.ChecksumIEEE(chunk[4:]))
	for _, tc := range []struct {
		data, tag []byte
		offset    int
	}{{p.Bytes(), chunk, 33}, {j.Bytes(), []byte("\xff\xe1\x00\x09ExifGPS"), 2}} {
		tagged := bytes.Join([][]byte{tc.data[:tc.offset], tc.tag, tc.data[tc.offset:], []byte("trailer")}, nil)
		clean, err := Strip(tagged)
		if err != nil || !bytes.Equal(clean, tc.data) {
			t.Fatalf("strip changed pixels or left tags: %v", err)
		}
		if _, err := Strip(clean[:len(clean)-1]); err == nil {
			t.Fatal("accepted truncated photo")
		}
	}
}

func TestJPEGConsumesExactlyTheScan(t *testing.T) {
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, image.NewGray(image.Rect(0, 0, 17, 13)), nil); err != nil {
		t.Fatal(err)
	}
	// One grayscale block. Each table assigns the one-bit code 0 to symbol
	// zero. The last scan refines the DC coefficient with a stuffed FF byte.
	dqt := append([]byte{255, 219, 0, 67, 0}, bytes.Repeat([]byte{1}, 64)...)
	table := append([]byte{1}, make([]byte, 16)...)
	dht := bytes.Join([][]byte{{255, 196, 0, 38, 0}, table, {16}, table}, nil)
	prefix := bytes.Join([][]byte{{255, 216}, dqt, {255, 194, 0, 11, 8, 0, 1, 0, 1, 1, 1, 17, 0}, dht}, nil)
	dc := []byte{255, 218, 0, 8, 1, 1, 0, 0, 0, 1, 127}
	ac := []byte{255, 218, 0, 8, 1, 1, 0, 1, 63, 0, 127}
	refine := []byte{255, 218, 0, 8, 1, 1, 0, 0, 0, 16, 255, 0}
	eoi := []byte{255, 217}
	progressive := bytes.Join([][]byte{prefix, dc, ac, refine, eoi}, nil)
	tagged := bytes.Join([][]byte{prefix, dc, {255, 254, 0, 4, 1, 2}, ac, refine, eoi}, nil)
	if got, err := Strip(tagged); err != nil || !bytes.Equal(got, progressive) {
		t.Fatal("failed to strip between scans", err)
	}
	restart := bytes.Join([][]byte{prefix, {255, 221, 0, 4, 0, 1}, {255, 218, 0, 8, 1, 1, 0, 0, 63, 0, 63, 255, 208, 63}, eoi}, nil)
	restart[2+len(dqt)+1] = 192
	restart[2+len(dqt)+8] = 9
	for _, clean := range [][]byte{buf.Bytes(), progressive, restart} {
		got, err := Strip(clean)
		if err != nil || !bytes.Equal(got, clean) {
			t.Fatal("changed a clean JPEG", err)
		}
		for _, extra := range [][]byte{[]byte("hidden non-image bytes"), {0}, {255, 0}, {255, 208}} {
			bad := bytes.Join([][]byte{clean[:len(clean)-2], extra, eoi}, nil)
			if _, err := Strip(bad); err == nil {
				t.Fatal("accepted unconsumed entropy bytes")
			}
		}
	}
	for _, bad := range [][]byte{
		bytes.Replace(progressive, dht, nil, 1), bytes.Replace(progressive, dqt, nil, 1),
		bytes.Replace(progressive, ac, append([]byte("extra"), ac...), 1),
		bytes.Replace(restart, []byte{255, 208}, []byte{0, 255, 208}, 1),
		bytes.Replace(restart, []byte{255, 208}, []byte{255, 209}, 1),
		bytes.Replace(restart, []byte{63, 255, 217}, []byte{62, 255, 217}, 1),
	} {
		if _, err := Strip(bad); err == nil {
			t.Fatal("accepted invalid table, padding, scan or restart marker")
		}
	}
}

func TestPNGRequiresOneCompleteIDATStream(t *testing.T) {
	var buf bytes.Buffer
	if err := png.Encode(&buf, image.NewRGBA(image.Rect(0, 0, 2, 2))); err != nil {
		t.Fatal(err)
	}
	pngData := buf.Bytes()
	start := bytes.Index(pngData, []byte("IDAT")) - 4
	end := start + 12 + int(binary.BigEndian.Uint32(pngData[start:]))
	pixels := pngData[start+8 : end-4]
	chunk := func(data []byte) []byte {
		b := binary.BigEndian.AppendUint32(nil, uint32(len(data)))
		b = append(b, "IDAT"...)
		b = append(b, data...)
		return binary.BigEndian.AppendUint32(b, crc32.ChecksumIEEE(b[4:]))
	}
	split := func(tail []byte) []byte {
		return bytes.Join([][]byte{pngData[:start], chunk(pixels[:3]), chunk(pixels[3:]), tail, pngData[end:]}, nil)
	}
	if _, err := Strip(split(nil)); err != nil {
		t.Fatal("split stream rejected", err)
	}
	for _, extra := range [][]byte{[]byte("trailer"), pixels} {
		if _, err := Strip(split(chunk(extra))); err == nil {
			t.Fatal("accepted unconsumed IDAT bytes")
		}
	}
}

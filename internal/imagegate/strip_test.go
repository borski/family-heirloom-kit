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

package imagegate

import "encoding/binary"

// Walk JPEG Huffman codes without recompressing pixels. For progressive AC
// refinement, one bit per coefficient records which values are already nonzero.
type jpegComponent struct {
	h, v     int
	quant    byte
	progress [64]byte
	nonzero  []uint64
}

type jpegFrame struct {
	kind                     byte
	width, height, h, v, dri int
	components               map[byte]*jpegComponent
	quant                    [4]bool
	tables                   [20]*huffman
}

func (f *jpegFrame) complete() bool {
	for _, c := range f.components {
		if c.progress[0] == 0 {
			return false
		}
	}
	return len(f.components) > 0
}

func (f *jpegFrame) segment(marker byte, p []byte) bool {
	if len(p) == 0 {
		return false
	}
	switch marker {
	case 0xdd:
		if len(p) != 2 {
			return false
		}
		f.dri = int(binary.BigEndian.Uint16(p))
	case 0xdb:
		for len(p) > 0 {
			id, size := p[0]&15, 1+int(p[0]>>4)
			if id > 3 || size > 2 || len(p) < 1+64*size {
				return false
			}
			f.quant[id] = true
			p = p[1:]
			for range 64 {
				if p[0] == 0 && (size == 1 || p[1] == 0) {
					return false
				}
				p = p[size:]
			}
		}
	case 0xc4:
		for len(p) > 0 {
			if len(p) < 17 || p[0]&0xec != 0 || f.kind == 0xc0 && p[0]&15 > 1 {
				return false
			}
			id := p[0]
			table := new(huffman)
			code, n := 0, 0
			for i, count := range p[1:17] {
				table.base[i] = n - code
				code += int(count)
				if code >= 2<<i { // The all-ones code is reserved for padding.
					return false
				}
				table.limit[i] = code
				code *= 2
				n += int(count)
			}
			if n == 0 || n > 256 || len(p) < 17+n {
				return false
			}
			table.values = p[17 : 17+n]
			for _, v := range table.values {
				if id < 16 && v > 11 || id >= 16 && v&15 > 10 {
					return false
				}
			}
			f.tables[id] = table
			p = p[17+n:]
		}
	default: // SOF0, SOF1 or SOF2, 8-bit grayscale or color.
		if f.kind != 0 || len(p) < 6 || p[0] != 8 || p[5] != 1 && p[5] != 3 || len(p) != 6+3*int(p[5]) {
			return false
		}
		f.kind = marker
		// DHT may precede the frame. Baseline permits only destinations 0 and 1.
		if marker == 0xc0 {
			for id, table := range f.tables {
				if table != nil && id&15 > 1 {
					return false
				}
			}
		}
		f.height, f.width = int(binary.BigEndian.Uint16(p[1:])), int(binary.BigEndian.Uint16(p[3:]))
		if f.height == 0 || f.width == 0 || f.width > 80_000_000/f.height {
			return false
		}
		f.components = map[byte]*jpegComponent{}
		for i := 6; i < len(p); i += 3 {
			id, hv, q := p[i], p[i+1], p[i+2]
			h, v := int(hv>>4), int(hv&15)
			if f.components[id] != nil || q > 3 || h < 1 || h > 4 || v < 1 || v > 4 {
				return false
			}
			f.components[id] = &jpegComponent{h: h, v: v, quant: q}
			f.h, f.v = max(f.h, h), max(f.v, v)
		}
	}
	return true
}

type huffman struct {
	base, limit [16]int
	values      []byte
}

type entropy struct {
	data         []byte
	pos, bits, n int
	eob          int
	failed       bool
}

func (b *entropy) read(n int) int {
	for b.n < n {
		if b.pos == len(b.data) {
			b.failed = true
			return 0
		}
		v := b.data[b.pos]
		b.pos++
		if v == 0xff {
			if b.pos == len(b.data) || b.data[b.pos] != 0 {
				b.failed = true
				return 0
			}
			b.pos++
		}
		b.bits = b.bits<<8 | int(v)
		b.n += 8
	}
	b.n -= n
	return b.bits >> b.n & ((1 << n) - 1)
}

func (b *entropy) symbol(table *huffman) int {
	code := 0
	for i, limit := range table.limit {
		code = code<<1 | b.read(1)
		if code < limit {
			return int(table.values[table.base[i]+code])
		}
	}
	b.failed = true
	return 0
}

func (b *entropy) aligned() bool {
	n := b.n
	return !b.failed && b.eob == 0 && b.read(n) == (1<<n)-1
}

func (b *entropy) ac(table *huffman, mask uint64, start, end int, progressive, refine bool) uint64 {
	k := start
	for k <= end && b.eob == 0 && !b.failed {
		rs := b.symbol(table)
		run, size := rs>>4, rs&15
		if size == 0 && run < 15 {
			if !progressive && run != 0 {
				b.failed = true
			}
			b.eob = 1<<run + b.read(run)
			break
		}
		if refine && size > 1 {
			b.failed = true
			break
		}
		b.read(size)
		// A run counts only zeroes. Existing coefficients get a refinement
		// bit each, even during an end-of-band run.
		for k <= end {
			if mask&(1<<k) != 0 {
				b.read(1)
			} else if run == 0 {
				break
			} else {
				run--
			}
			k++
		}
		if k > end {
			b.failed = true
			break
		}
		if size != 0 {
			mask |= 1 << k
		}
		k++
	}
	if b.eob > 0 {
		b.eob--
		for refine && k <= end {
			if mask&(1<<k) != 0 {
				b.read(1)
			}
			k++
		}
	}
	return mask
}

func (f *jpegFrame) scan(header, data []byte) int {
	if len(header) < 6 || int(header[0]) > len(f.components) || len(header) != 4+2*int(header[0]) {
		return -1
	}
	params := header[len(header)-3:]
	start, end, high, low := int(params[0]), int(params[1]), params[2]>>4, params[2]&15
	progressive := f.kind == 0xc2
	if progressive {
		if start > end || end > 63 || start == 0 && end != 0 || start != 0 && header[0] != 1 ||
			low > 13 || high != 0 && high != low+1 {
			return -1
		}
	} else if start != 0 || end != 63 || params[2] != 0 {
		return -1
	}
	mcus := ((f.width + 8*f.h - 1) / (8 * f.h)) * ((f.height + 8*f.v - 1) / (8 * f.v))
	type block struct {
		c      *jpegComponent
		dc, ac *huffman
	}
	var blocks []block
	for i := 1; i < len(header)-3; i += 2 {
		c := f.components[header[i]]
		dc, ac := header[i+1]>>4, header[i+1]&15
		if c == nil || !f.quant[c.quant] || dc > 3 || ac > 3 || f.kind == 0xc0 && (dc > 1 || ac > 1) ||
			start == 0 && high == 0 && f.tables[dc] == nil || end > 0 && f.tables[16+ac] == nil ||
			start != 0 && c.progress[0] == 0 {
			return -1
		}
		for k := start; k <= end; k++ {
			if high == 0 && c.progress[k] != 0 || high != 0 && c.progress[k] != high+1 {
				return -1
			}
			c.progress[k] = low + 1
		}
		count := c.h * c.v
		if header[0] == 1 {
			count = 1
			mcus = ((f.width*c.h + 8*f.h - 1) / (8 * f.h)) * ((f.height*c.v + 8*f.v - 1) / (8 * f.v))
			if progressive && start != 0 && c.nonzero == nil {
				c.nonzero = make([]uint64, mcus)
			}
		}
		for range count {
			blocks = append(blocks, block{c, f.tables[dc], f.tables[16+ac]})
		}
	}
	if len(blocks) > 10 {
		return -1
	}
	b := entropy{data: data}
	for m := range mcus {
		if f.dri != 0 && m > 0 && m%f.dri == 0 {
			if !b.aligned() || b.pos+2 > len(data) || data[b.pos] != 0xff || data[b.pos+1] != 0xd0+byte((m/f.dri-1)%8) {
				return -1
			}
			b.pos += 2
		}
		for _, block := range blocks {
			if start == 0 {
				if high == 0 {
					b.read(b.symbol(block.dc))
				} else {
					b.read(1)
				}
			}
			if end != 0 {
				if progressive {
					mask := block.c.nonzero
					mask[m] = b.ac(block.ac, mask[m], start, end, true, high != 0)
				} else {
					b.ac(block.ac, 0, 1, end, false, false)
				}
			}
			if b.failed {
				return -1
			}
		}
	}
	if !b.aligned() {
		return -1
	}
	return b.pos
}

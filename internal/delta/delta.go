// Package delta describes a new file as pieces of an old one plus the bytes
// that changed, so only those bytes need to travel. It finds shared runs the
// way rsync does: a rolling checksum over the new file looked up among the
// blocks of the old one, then grown byte by byte on both sides.
package delta

import "bytes"

const block = 4096

// Op is one piece of the new file, taken from the old file (Old) or from the
// new file itself, starting at Off in that file.
type Op struct {
	Old bool
	Off int64
	Len int64
}

// Diff returns the pieces that make up next, in order.
func Diff(prev, next []byte) []Op {
	if len(prev) < block || len(next) < block {
		return []Op{{Len: int64(len(next))}}
	}
	index := map[uint32][]int{}
	for o := 0; o+block <= len(prev); o += block {
		sum := newRoller(prev[o : o+block]).sum()
		index[sum] = append(index[sum], o)
	}
	var ops []Op
	lit, p := 0, 0
	r := newRoller(next[:block])
	for p+block <= len(next) {
		if o, ok := match(index[r.sum()], prev, next[p:p+block]); ok {
			start, from := p, o
			for start > lit && from > 0 && next[start-1] == prev[from-1] {
				start--
				from--
			}
			end, to := p+block, o+block
			for end < len(next) && to < len(prev) && next[end] == prev[to] {
				end++
				to++
			}
			if start > lit {
				ops = append(ops, Op{Off: int64(lit), Len: int64(start - lit)})
			}
			ops = append(ops, Op{Old: true, Off: int64(from), Len: int64(end - start)})
			lit, p = end, end
			if p+block <= len(next) {
				r = newRoller(next[p : p+block])
			}
			continue
		}
		if p+block < len(next) {
			r.roll(next[p], next[p+block])
		}
		p++
	}
	if lit < len(next) {
		ops = append(ops, Op{Off: int64(lit), Len: int64(len(next) - lit)})
	}
	return ops
}

// Changed counts the bytes that must be sent because the old file lacks them.
func Changed(ops []Op) int64 {
	var n int64
	for _, op := range ops {
		if !op.Old {
			n += op.Len
		}
	}
	return n
}

func match(offsets []int, prev, want []byte) (int, bool) {
	for i, o := range offsets {
		if i == 8 {
			break
		}
		if bytes.Equal(prev[o:o+block], want) {
			return o, true
		}
	}
	return 0, false
}

type roller struct{ a, b uint32 }

func newRoller(window []byte) roller {
	var r roller
	for i, c := range window {
		r.a += uint32(c)
		r.b += uint32(len(window)-i) * uint32(c)
	}
	return r
}

func (r *roller) roll(out, in byte) {
	r.a += uint32(in) - uint32(out)
	r.b += r.a - block*uint32(out)
}

func (r roller) sum() uint32 { return r.a&0xffff | r.b<<16 }

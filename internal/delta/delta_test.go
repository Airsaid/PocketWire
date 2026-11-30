package delta

import (
	"bytes"
	"math/rand"
	"testing"
)

func rebuild(prev, next []byte, ops []Op) []byte {
	var out []byte
	for _, op := range ops {
		src := next
		if op.Old {
			src = prev
		}
		out = append(out, src[op.Off:op.Off+op.Len]...)
	}
	return out
}

func TestDiff(t *testing.T) {
	rng := rand.New(rand.NewSource(1))
	random := func(n int) []byte {
		b := make([]byte, n)
		rng.Read(b)
		return b
	}
	prev := random(300_000)
	edited := append(append(append([]byte{}, prev[:100_000]...), random(5000)...), prev[103_000:]...)
	cases := []struct {
		name    string
		next    []byte
		maxSent int64
	}{
		{"same", prev, 0},
		{"edited in the middle", edited, 5000 + 2*block},
		{"unrelated", random(200_000), 200_000},
		{"small", []byte("tiny"), 4},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			ops := Diff(prev, c.next)
			if got := rebuild(prev, c.next, ops); !bytes.Equal(got, c.next) {
				t.Fatalf("rebuilt %d bytes, want the %d of next", len(got), len(c.next))
			}
			if sent := Changed(ops); sent > c.maxSent {
				t.Fatalf("sends %d bytes, want at most %d", sent, c.maxSent)
			}
		})
	}
}

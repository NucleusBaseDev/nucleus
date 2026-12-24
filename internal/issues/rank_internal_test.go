package issues

import (
	"fmt"
	"math/rand/v2"
	"testing"
)

func TestRankBetween(t *testing.T) {
	for _, c := range []struct{ lo, hi, want string }{
		{"", "", "500000000000"},
		{"", "500000000000", "499999999999"},
		{"", "500000000000V", "499999999999"},
		{"500000000000", "", "500000000001"},
		{"500000000000V", "", "500000000001"},
		{"500000000000", "500000000009", "500000000001"},
		{"500000000000", "500000000001", "500000000000V"},
		{"500000000000z", "500000000001", "500000000000zV"},
		{"500000000000", "500000000000V", "500000000000F"},
		{"500000000000F", "500000000000G", "500000000000FV"},
		{"500000000000F", "500000000000F1", "500000000000F0V"},
		{"500000000000", "500000000000001", "500000000000000V"},
	} {
		if got, ok := rankBetween(c.lo, c.hi); !ok || got != c.want {
			t.Errorf("between %q and %q = %q %v, want %q", c.lo, c.hi, got, ok, c.want)
		}
	}
	for name, c := range map[string]struct{ lo, hi string }{
		"equal":           {"500000000000", "500000000000"},
		"the wrong way":   {"500000000001", "500000000000"},
		"malformed":       {"a0", ""},
		"ends in zero":    {"500000000000V0", ""},
		"no room above":   {"", "000000000000"},
		"no room below":   {"999999999999", ""},
		"unknown letters": {"500000000000é", "500000000001"},
	} {
		t.Run(name, func(t *testing.T) {
			if got, ok := rankBetween(c.lo, c.hi); ok {
				t.Fatalf("between %q and %q = %q, want none", c.lo, c.hi, got)
			}
		})
	}
}

// Any run of moves keeps ranks in order, until one is too long.
func TestRankBetweenStaysInOrder(t *testing.T) {
	r := rand.New(rand.NewPCG(1, 2))
	ranks := []string{""}
	for range 3000 {
		k := r.IntN(len(ranks))
		hi := ""
		if k+1 < len(ranks) {
			hi = ranks[k+1]
		}
		got, ok := rankBetween(ranks[k], hi)
		if !ok || got <= ranks[k] || hi != "" && got >= hi {
			t.Fatalf("between %q and %q = %q %v", ranks[k], hi, got, ok)
		}
		ranks = append(ranks[:k+1], append([]string{got}, ranks[k+1:]...)...)
	}
}

// The same gap takes hundreds of moves, from either side, before the ranks
// need spreading.
func TestRankLengthInOneGap(t *testing.T) {
	for _, below := range []bool{true, false} {
		t.Run(fmt.Sprint("towards the lower issue ", below), func(t *testing.T) {
			lo, hi, moves := wholeRank(1), wholeRank(2), 0
			for ; ; moves++ {
				got, ok := rankBetween(lo, hi)
				if !ok {
					break
				}
				if below {
					lo = got
				} else {
					hi = got
				}
			}
			if moves < 200 {
				t.Fatalf("only %d moves fit", moves)
			}
		})
	}
}

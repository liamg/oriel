// Package diff finds the shortest edit script between two sequences: Myers' O(ND) algorithm.
package diff

import "bytes"

// maxEdits is the most edits Script looks for a shortest script in; past it, a and b are taken as replaced whole.
// Its trace holds about D² ints, so this keeps a rewrite's diff to tens of megabytes.
const maxEdits = 2000

// Script is the edit script from a to b: '=' keep, '-' delete from a, '+' insert from b; deletions before insertions
// within a change, as git writes them.
func Script(a, b []string) []byte {
	n, m := len(a), len(b)
	if n == 0 || m == 0 || n+m == 0 {
		return append(bytes.Repeat([]byte{'-'}, n), bytes.Repeat([]byte{'+'}, m)...)
	}
	most := n + m
	off := most
	v := make([]int, 2*most+2)
	var trace []diagonals
	for d := 0; d <= most; d++ {
		if d > maxEdits {
			return append(bytes.Repeat([]byte{'-'}, n), bytes.Repeat([]byte{'+'}, m)...)
		}
		lo, hi := max(off-d-1, 0), min(off+d+2, len(v))
		trace = append(trace, diagonals{lo: lo, v: append([]int(nil), v[lo:hi]...)})
		for k := -d; k <= d; k += 2 {
			var x int
			if k == -d || k != d && v[off+k-1] < v[off+k+1] {
				x = v[off+k+1]
			} else {
				x = v[off+k-1] + 1
			}
			y := x - k
			for x < n && y < m && a[x] == b[y] {
				x++
				y++
			}
			v[off+k] = x
			if x >= n && y >= m {
				return backtrack(trace, d, n, m, off)
			}
		}
	}
	return nil
}

// diagonals are v as a step of Script found it, over the diagonals that step reads (its d±1 either side), from lo.
type diagonals struct {
	lo int
	v  []int
}

func (g diagonals) at(i int) int { return g.v[i-g.lo] }

func backtrack(trace []diagonals, d, n, m, off int) []byte {
	var ops []byte
	x, y := n, m
	for ; d > 0; d-- {
		v := trace[d]
		k := x - y
		var pk int
		if k == -d || k != d && v.at(off+k-1) < v.at(off+k+1) {
			pk = k + 1
		} else {
			pk = k - 1
		}
		px := v.at(off + pk)
		py := px - pk
		for x > px && y > py {
			ops = append(ops, '=')
			x--
			y--
		}
		if x == px {
			ops = append(ops, '+')
			y--
		} else {
			ops = append(ops, '-')
			x--
		}
	}
	for x > 0 && y > 0 {
		ops = append(ops, '=')
		x--
		y--
	}
	for i, j := 0, len(ops)-1; i < j; i, j = i+1, j-1 {
		ops[i], ops[j] = ops[j], ops[i]
	}
	// Within each run of changes, deletions first.
	for i := 0; i < len(ops); {
		if ops[i] == '=' {
			i++
			continue
		}
		j := i
		dels := 0
		for j < len(ops) && ops[j] != '=' {
			if ops[j] == '-' {
				dels++
			}
			j++
		}
		for k := i; k < j; k++ {
			if k-i < dels {
				ops[k] = '-'
			} else {
				ops[k] = '+'
			}
		}
		i = j
	}
	return ops
}

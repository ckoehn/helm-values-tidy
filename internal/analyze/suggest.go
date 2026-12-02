package analyze

import (
	"strings"

	"github.com/ckoehn/helm-values-tidy/internal/schema"
)

// maxSuggestDistance is the largest edit distance at which a defined key is
// still suggested for an unknown one.
const maxSuggestDistance = 2

// suggest returns the path of the key in defaults or declared by sch that is
// closest to key, or "" if none is close enough. Keys are compared case-insensitively. A
// candidate qualifies if its distance is at most maxSuggestDistance and less
// than half the length of key, so short keys don't get arbitrary matches.
// Ties go to the alphabetically first key.
func suggest(prefix, key string, defaults map[string]any, sch *schema.Node) string {
	lk := strings.ToLower(key)
	n := len([]rune(key))
	best, bestDist := "", maxSuggestDistance+1
	consider := func(cand string) {
		d := distance(lk, strings.ToLower(cand))
		if d*2 >= n {
			return
		}
		if d < bestDist || (d == bestDist && cand < best) {
			best, bestDist = cand, d
		}
	}
	for cand := range defaults {
		consider(cand)
	}
	if sch != nil {
		for cand := range sch.Props {
			consider(cand)
		}
	}
	if best == "" {
		return ""
	}
	return join(prefix, best)
}

// distance returns the optimal string alignment distance between a and b:
// the number of rune insertions, deletions, substitutions and transpositions
// of adjacent runes needed to turn a into b.
func distance(a, b string) int {
	ra, rb := []rune(a), []rune(b)
	// Three rows of the DP matrix: i-2, i-1 and i.
	prev2 := make([]int, len(rb)+1)
	prev := make([]int, len(rb)+1)
	cur := make([]int, len(rb)+1)
	for j := range prev {
		prev[j] = j
	}
	for i := 1; i <= len(ra); i++ {
		cur[0] = i
		for j := 1; j <= len(rb); j++ {
			cost := 1
			if ra[i-1] == rb[j-1] {
				cost = 0
			}
			cur[j] = min(prev[j]+1, cur[j-1]+1, prev[j-1]+cost)
			if i > 1 && j > 1 && ra[i-1] == rb[j-2] && ra[i-2] == rb[j-1] {
				cur[j] = min(cur[j], prev2[j-2]+1)
			}
		}
		prev2, prev, cur = prev, cur, prev2
	}
	return prev[len(rb)]
}

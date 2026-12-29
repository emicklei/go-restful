package restful

import (
	"strconv"
	"strings"
)

type mime struct {
	media   string
	quality float64
}

// insertMime adds a mime to a list and keeps it sorted by quality.
func insertMime(l []mime, e mime) []mime {
	for i, each := range l {
		// if current mime has lower quality then insert before
		if e.quality > each.quality {
			left := append([]mime{}, l[0:i]...)
			return append(append(left, e), l[i:]...)
		}
	}
	return append(l, e)
}

const qFactorWeightingKey = "q"

// sortedMimes returns a list of mime sorted (desc) by its specified quality.
// e.g. text/html,application/xhtml+xml,application/xml;q=0.9,image/webp,image/apng,*/*;q=0.8,application/signed-exchange;v=b3
func sortedMimes(accept string) (sorted []mime) {
	for _, each := range strings.Split(accept, ",") {
		parts := strings.Split(each, ";")
		media := strings.TrimSpace(parts[0])
		if media == "" {
			continue
		}
		// Media-type parameters may precede the q parameter, e.g.
		// "text/plain;format=flowed;q=0.5", so scan all parameters for it.
		quality := 1.0
		valid := true
		for _, param := range parts[1:] {
			name, value, found := strings.Cut(param, "=")
			if !found || strings.TrimSpace(name) != qFactorWeightingKey {
				continue
			}
			f, err := strconv.ParseFloat(strings.TrimSpace(value), 64)
			if err != nil {
				traceLogger.Printf("unable to parse quality in %s, %v", each, err)
				valid = false
			} else {
				quality = f
			}
			break
		}
		if valid {
			sorted = insertMime(sorted, mime{media, quality})
		}
	}
	return
}

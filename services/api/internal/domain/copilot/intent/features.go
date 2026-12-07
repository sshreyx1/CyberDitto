package intent

import (
	"math"
	"regexp"
	"sort"
	"strings"
	"unicode"
)

// FeatureVersion identifies the featurisation below. A model trained with
// a different version is refused at load, because the same weights would
// mean different things.
const FeatureVersion = 1

// Placeholder tokens for identifiers: the model should learn "a control
// ID" or "a technique ID", not each individual ID.
var (
	reUUID      = regexp.MustCompile(`(?i)\b[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}\b`)
	reTechnique = regexp.MustCompile(`(?i)\bt\d{4}(\.\d{3})?\b`)
	reControl   = regexp.MustCompile(`(?i)\bcd-[a-z]+-\d{3}\b`)
	reIPv4      = regexp.MustCompile(`\b\d{1,3}(\.\d{1,3}){3}\b`)
)

// Tokens lowercases text, replaces identifiers with placeholders and
// splits on anything that isn't a letter or digit.
func Tokens(text string) []string {
	s := strings.ToLower(text)
	s = reUUID.ReplaceAllString(s, " zuuid ")
	s = reControl.ReplaceAllString(s, " zctrl ")
	s = reTechnique.ReplaceAllString(s, " ztech ")
	s = reIPv4.ReplaceAllString(s, " zip ")
	s = strings.ReplaceAll(s, "'", "")
	fields := strings.FieldsFunc(s, func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) })
	for i, f := range fields {
		if isNumber(f) {
			fields[i] = "znum"
		}
	}
	return fields
}

func isNumber(s string) bool {
	for _, r := range s {
		if !unicode.IsDigit(r) {
			return false
		}
	}
	return s != ""
}

// Feature weights: whole words and word pairs carry more signal than
// character trigrams, which are there to cope with typos and inflections.
const (
	weightUnigram = 1.0
	weightBigram  = 1.0
	weightTrigram = 0.4
)

// Sparse is a feature vector as sorted, de-duplicated indices.
type Sparse struct {
	Index []int
	Value []float64
}

// Featurize maps text to an L2-normalised sparse vector of hashed n-gram
// features in [0, dims).
func Featurize(text string, dims int) Sparse {
	acc := map[int]float64{}
	add := func(key string, w float64) { acc[int(fnv32(key)%uint32(dims))] += w }

	toks := Tokens(text)
	prev := "^"
	for _, t := range toks {
		add("w|"+t, weightUnigram)
		add("b|"+prev+"|"+t, weightBigram)
		prev = t
		padded := []rune("^" + t + "$")
		for i := 0; i+3 <= len(padded); i++ {
			add("c|"+string(padded[i:i+3]), weightTrigram)
		}
	}
	if len(toks) > 0 {
		add("b|"+prev+"|$", weightBigram)
	}
	add("len|"+lengthBucket(len(toks)), 0.5)

	idx := make([]int, 0, len(acc))
	for i := range acc {
		idx = append(idx, i)
	}
	sort.Ints(idx)
	var norm float64
	for _, i := range idx {
		norm += acc[i] * acc[i]
	}
	norm = math.Sqrt(norm)
	v := Sparse{Index: idx, Value: make([]float64, len(idx))}
	for k, i := range idx {
		v.Value[k] = acc[i] / norm
	}
	return v
}

func lengthBucket(n int) string {
	switch {
	case n <= 1:
		return "1"
	case n <= 3:
		return "2-3"
	case n <= 6:
		return "4-6"
	default:
		return "7+"
	}
}

// fnv32 is FNV-1a: tiny, fast and stable across Go versions and
// platforms, which a model file depends on.
func fnv32(s string) uint32 {
	h := uint32(2166136261)
	for i := 0; i < len(s); i++ {
		h ^= uint32(s[i])
		h *= 16777619
	}
	return h
}

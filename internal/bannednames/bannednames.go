// Package bannednames holds the names the public pages and seed must never use.
//
// The words are spelled backwards so that this file does not itself match the
// plain name search run over the repository before a public sync, the same way
// Plant Desk's testing/bannedNames.ts and web/src/terms.test.ts do it.
package bannednames

import "strings"

var reversed = []string{"surrev", "wolfrewop", "dirgilibats", "tsoobyticapac", "tsoobrepyh"}

// Alternation returns the banned names as a regexp alternation, plus the
// product-unit codes, for use inside a case-insensitive group.
func Alternation() string {
	words := make([]string, 0, len(reversed)+1)
	for _, w := range reversed {
		r := []rune(w)
		for i, j := 0, len(r)-1; i < j; i, j = i+1, j-1 {
			r[i], r[j] = r[j], r[i]
		}
		words = append(words, string(r))
	}
	words = append(words, `\bPU[xCN]\b`)
	return strings.Join(words, "|")
}

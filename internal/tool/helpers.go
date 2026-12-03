package tool

import (
	"bytes"
	"unicode/utf8"
)

// isBinaryData reports whether sample appears to contain binary data rather than UTF-8 text.
// It treats NUL bytes or invalid UTF-8 (allowing a single truncated multi-byte rune at the end
// of the sample buffer) as binary.
func isBinaryData(sample []byte) bool {
	if len(sample) == 0 {
		return false
	}
	if bytes.IndexByte(sample, 0) != -1 {
		return true
	}
	if utf8.Valid(sample) {
		return false
	}

	// Allow an incomplete multi-byte UTF-8 rune split at the end of the sample buffer.
	start := len(sample) - 1
	for i := 0; i < 3 && start > 0 && (sample[start]&0xC0) == 0x80; i++ {
		start--
	}
	if b := sample[start]; b >= 0xC2 && b <= 0xF4 && !utf8.FullRune(sample[start:]) {
		return !utf8.Valid(sample[:start])
	}
	return true
}

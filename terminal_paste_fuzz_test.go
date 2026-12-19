// Copyright (c) 2026 the go-widgets/toolkit authors. All rights reserved.
// Use of this source code is governed by a BSD-3-Clause license that can be
// found in the LICENSE file at the root of this repository.

package toolkit

import (
	"strings"
	"testing"
	"unicode"
	"unicode/utf8"
)

// FuzzSanitizePaste: whatever is pasted, what reaches the program holds no
// control character but tab and CR, no C1 control, no Unicode format
// character, no bracketed-paste terminator, and is valid UTF-8; and
// sanitising is idempotent.
func FuzzSanitizePaste(f *testing.F) {
	for _, s := range []string{"", "ls -l\r\n", "\x1b[201~", "\x1b[20\x1b[201~1~", "a\u202eb", "\xff\xfe", "\u200b\ufeff", "\x9b31m"} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, in string) {
		out := SanitizePaste(in)
		if !utf8.ValidString(out) {
			t.Fatalf("invalid UTF-8 in %q", out)
		}
		if strings.Contains(out, "\x1b") {
			t.Fatalf("ESC survived in %q", out)
		}
		for _, r := range out {
			if r == '\t' || r == '\r' {
				continue
			}
			if r < 0x20 || r >= 0x7f && r <= 0x9f || unicode.Is(unicode.Cf, r) {
				t.Fatalf("%U survived in %q", r, out)
			}
		}
		if again := SanitizePaste(out); again != out {
			t.Fatalf("not idempotent: %q then %q", out, again)
		}
	})
}

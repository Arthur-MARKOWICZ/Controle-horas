package holidays

import "testing"

func TestJSStringHelpers(t *testing.T) {
	trims := []struct{ input, want string }{
		{"  a b  ", "a b"},
		{"\ufeff\u00a0x\u3000\u2028", "x"},
		{"\u0085x\u0085", "\u0085x\u0085"}, // JS trim keeps NEL; unicode.IsSpace would drop it
		{"   ", ""},
	}
	for _, testCase := range trims {
		if got := trimJS(testCase.input); got != testCase.want {
			t.Errorf("trimJS(%q) = %q, want %q", testCase.input, got, testCase.want)
		}
	}
	if lengthJS("a\u00e9\U0001F600") != 4 {
		t.Errorf("lengthJS counts UTF-16 units: %d", lengthJS("a\u00e9\U0001F600"))
	}
	slices := []struct {
		input string
		limit int
		want  string
	}{
		{"abcdef", 3, "abc"},
		{"ab", 3, "ab"},
		{"a\U0001F600b", 2, "a"}, // the pair would be split: dropped whole
		{"a\U0001F600b", 3, "a\U0001F600"},
	}
	for _, testCase := range slices {
		if got := sliceJS(testCase.input, testCase.limit); got != testCase.want {
			t.Errorf("sliceJS(%q, %d) = %q, want %q", testCase.input, testCase.limit, got, testCase.want)
		}
	}
}

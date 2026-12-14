package ocr

import "testing"

func TestCheckout(t *testing.T) {
	n := func(v int) *int { return &v }
	cases := []struct {
		in    string
		score *int
		want  string
	}{
		{"T20 D6", n(72), "T20 D6"},
		{"1 D20", n(41), "1 D20"}, // single 1, double 20
		{"7 D8", n(16), "D8"},     // dart counter digit read in front
		{"T20  T20 D20", n(160), "T20 T20 D20"},
		{"BULL", n(50), "BULL"},
		{"T20 T20 Bull", n(170), "T20 T20 BULL"},
		{"T19 D20", n(97), "T19 D20"},
		{"9", n(321), ""},           // dart counter alone
		{"T20 D20", n(80), ""},      // more than the score
		{"T20 D6", n(80), "T20 D6"}, // darts left mid-visit (8 thrown)
		{"Bull", n(130), "BULL"},    // last dart after T20 T20
		{"T20 D16", nil, "T20 D16"}, // score unknown: format check only
		{"TT20", n(60), ""},
	}
	for _, c := range cases {
		if got := Checkout(c.in, c.score); got != c.want {
			t.Errorf("Checkout(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

func TestName(t *testing.T) {
	for in, want := range map[string]string{
		"Anderson (18)": "Anderson",
		"Van der Velde": "Van der Velde",
		" Anderson (1":  "Anderson",
		"-":             "",
		"van Gerwen  ":  "Van Gerwen",
		"l.ee":          "Lee",
		"J. Smith":      "J. Smith",
		"Gilding 28)":   "Gilding",
	} {
		if got := Name(in); got != want {
			t.Errorf("Name(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestNumber(t *testing.T) {
	if n, ok := Number("321"); !ok || n != 321 {
		t.Fatal(n, ok)
	}
	for _, bad := range []string{"", "1234", "3a"} {
		if _, ok := Number(bad); ok {
			t.Errorf("Number(%q) accepted", bad)
		}
	}
}

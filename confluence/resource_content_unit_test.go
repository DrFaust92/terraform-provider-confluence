package confluence

import "testing"

func TestResourceContentDiffBody(t *testing.T) {
	t.Parallel()
	cases := []struct {
		old, new string
		want     bool
	}{
		{"<p>a</p>", "<p>a</p>", true},
		{"  <p>a</p>\n", "<p>a</p>", true},
		{`<ac:structured-macro ac:name="toc" ac:macro-id="1a2b-3c" />`, `<ac:structured-macro ac:name="toc" ac:macro-id="9f8e" />`, true},
		{"<p>a</p>", "<p>b</p>", false},
	}
	for _, tc := range cases {
		if got := resourceContentDiffBody("body", tc.old, tc.new, nil); got != tc.want {
			t.Errorf("resourceContentDiffBody(%q, %q) = %t, want %t", tc.old, tc.new, got, tc.want)
		}
	}
}

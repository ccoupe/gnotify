package display

import (
	"reflect"
	"strings"
	"testing"
	"unicode/utf8"
)

func TestLayoutLines(t *testing.T) {
	measure := func(s string) float32 { return float32(utf8.RuneCountInString(s)) }
	for _, tt := range []struct {
		name, text string
		width      float32
		want       []string
	}{
		{"empty", "  \n\t", 8, nil},
		{"two words get separate lines", "Hello world", 20, []string{"Hello", "world"}},
		{"four words on two lines", "one two six ten", 8, []string{"one two", "six ten"}},
		{"overflow creates pages", "one two six ten more", 8, []string{"one two", "six ten", "more"}},
		{"whitespace", "one\n two\t six", 8, []string{"one two", "six"}},
		{"long word", "abcdefghij", 4, []string{"abcd", "efgh", "ij"}},
		{"unicode", "é世界你好", 2, []string{"é世", "界你", "好"}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			got := layoutLines(tt.text, tt.width, measure)
			if !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("layout = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestLayoutUsesRenderedWidth(t *testing.T) {
	measure := func(s string) float32 {
		return float32(len(s) + 2*strings.Count(s, "W"))
	}
	got := layoutLines("WW ii ii", 6, measure)
	want := []string{"WW", "ii ii"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("layout = %q, want %q", got, want)
	}
}

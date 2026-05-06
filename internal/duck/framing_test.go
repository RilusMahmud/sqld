package duck

import (
	"bufio"
	"strings"
	"testing"
)

func TestReadBlocks(t *testing.T) {
	cases := []struct {
		name     string
		input    string
		sentinel string
		want     []string
	}{
		{
			name:     "single block then sentinel",
			input:    `[{"id":1}]` + "\n" + `[{"x":"S"}]` + "\n",
			sentinel: "S",
			want:     []string{`[{"id":1}]`},
		},
		{
			name:     "no result blocks, just sentinel",
			input:    `[{"x":"S"}]`,
			sentinel: "S",
			want:     nil,
		},
		{
			name:     "multiple blocks then sentinel",
			input:    `[{"a":1}] [{"b":2}] [{"x":"S"}]`,
			sentinel: "S",
			want:     []string{`[{"a":1}]`, `[{"b":2}]`},
		},
		{
			name:     "brackets in string don't break parsing",
			input:    `[{"s":"hello [world]"}] [{"x":"S"}]`,
			sentinel: "S",
			want:     []string{`[{"s":"hello [world]"}]`},
		},
		{
			name:     "escaped quotes",
			input:    `[{"s":"he said \"hi\""}] [{"x":"S"}]`,
			sentinel: "S",
			want:     []string{`[{"s":"he said \"hi\""}]`},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			r := bufio.NewReader(strings.NewReader(tc.input))
			got, err := readBlocks(r, tc.sentinel)
			if err != nil {
				t.Fatalf("readBlocks: %v", err)
			}
			if len(got) != len(tc.want) {
				t.Fatalf("got %d blocks, want %d: %v", len(got), len(tc.want), got)
			}
			for i := range got {
				if got[i] != tc.want[i] {
					t.Errorf("block %d = %q, want %q", i, got[i], tc.want[i])
				}
			}
		})
	}
}

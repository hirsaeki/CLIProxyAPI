package gemini

import (
	"reflect"
	"testing"
)

func TestPassthroughGeminiResponseStreamForkFraming(t *testing.T) {
	for _, tc := range []struct {
		name, frame string
		want        []string
	}{
		{"bare", `{"candidates":[]}`, []string{`{"candidates":[]}`}},
		{"event", "event: message\ndata: {\"a\":\ndata: 1}\n\n", []string{"{\"a\":\n1}"}},
		{"heartbeat", ": ping\n\n", []string{}},
		{"sentinel", "data: [DONE]\n\n", []string{}},
		{"opaque", "data: data: x\n\n", []string{"data: x"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var state any
			chunks := passthroughGeminiResponseStreamFork(t.Context(), "", nil, nil, []byte(tc.frame), &state)
			got := make([]string, 0, len(chunks))
			for _, c := range chunks {
				got = append(got, string(c))
			}
			if !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("chunks = %q, want %q", got, tc.want)
			}
		})
	}
}

package gemini

import (
	"bytes"
	"context"

	translatorcommon "github.com/router-for-me/CLIProxyAPI/v8/internal/translator/common"
)

// passthroughGeminiResponseStreamFork drops empty SSE events and passes the
// normalized payload to the upstream Gemini translator.
func passthroughGeminiResponseStreamFork(ctx context.Context, model string, originalRequest, request, rawJSON []byte, param *any) [][]byte {
	if payload, isSSE := translatorcommon.SSEEventPayload(rawJSON); isSSE {
		if len(payload) == 0 {
			return [][]byte{}
		}
		// Already-decoded data is opaque. Do not let the legacy single-line
		// parser peel off a second data prefix inside the payload.
		if bytes.HasPrefix(payload, []byte("data:")) {
			return [][]byte{payload}
		}
		rawJSON = payload
	}
	return PassthroughGeminiResponseStream(ctx, model, originalRequest, request, rawJSON, param)
}

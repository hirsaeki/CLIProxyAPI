package helps

import "context"

// SetTranslatedTerminalDeliveryFork installs an optional, stream-local
// terminal delivery override. Returning false keeps the default behavior.
func (b *StreamUsageBuffer) SetTranslatedTerminalDeliveryFork(deliver func(context.Context, error) bool) {
	b.translatedTerminalDeliveryFork = deliver
}

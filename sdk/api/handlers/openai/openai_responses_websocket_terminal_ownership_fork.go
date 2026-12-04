package openai

import "sync/atomic"

// Tests may pause after claiming terminal ownership but before the write lock.
var responsesWebsocketTerminalOwnershipClaimedForkHook atomic.Pointer[func()]

func (w *responsesWebsocketWriter) claimTerminalPayloadOwnershipFork() bool {
	if !w.closing.CompareAndSwap(false, true) {
		return false
	}
	if hook := responsesWebsocketTerminalOwnershipClaimedForkHook.Load(); hook != nil && *hook != nil {
		(*hook)()
	}
	return true
}

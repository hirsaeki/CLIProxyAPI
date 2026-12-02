package util

func init() {
	reviewedInPlaceByteWrites["internal/runtime/executor/helps/sse_json_assembler.go"] = reviewedInPlaceByteWrite{
		count:  3,
		reason: "reorders rawJSONCandidate structs in the assembler's private candidate slice; copy moves slice headers but does not write to any candidate payload buffer",
	}
}

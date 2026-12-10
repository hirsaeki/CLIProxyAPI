package executor

import (
	"context"
	"fmt"
	"net/http"
	"strings"

	"github.com/google/uuid"
	"github.com/router-for-me/CLIProxyAPI/v8/internal/logging"
	"github.com/router-for-me/CLIProxyAPI/v8/internal/vertexlocations"
	"github.com/router-for-me/CLIProxyAPI/v8/sdk/cliproxy/usage"
	log "github.com/sirupsen/logrus"
)

// vertexRegionTraceFork only records bounded route codes and decisions, never
// URLs, credentials, request bodies, response text, or transport error text.
type vertexRegionTraceFork struct {
	logger     *log.Entry
	ctx        context.Context
	model      string
	attempts   int
	active     bool
	lastRegion string
	primary    string
	paygoTier  string
	escalated  bool
}

func newVertexRegionTraceFork(ctx context.Context, model, primary string) *vertexRegionTraceFork {
	return &vertexRegionTraceFork{ctx: ctx, model: model, primary: primary}
}

func sanitizeVertexRegionLogLocationFork(location string) string {
	if !vertexRegionLocationCodeFork(location) {
		return "unrecognized"
	}
	return location
}

func (t *vertexRegionTraceFork) entry() *log.Entry {
	if t.logger != nil {
		return t.logger
	}
	// Do not print an arbitrary client-supplied model alias or location.
	model := t.model
	if len(model) > 128 || !strings.HasPrefix(model, "gemini-") || strings.IndexFunc(model, func(c rune) bool {
		return !(c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || c == '-' || c == '.')
	}) >= 0 {
		model = "unrecognized"
	}
	primary := sanitizeVertexRegionLogLocationFork(t.primary)
	t.logger = log.WithField("primary_region", primary)
	if model != "unrecognized" {
		t.logger = t.logger.WithField("model", model)
	}
	// HTTP middleware generates canonical UUIDv7 IDs. Embedded callers may
	// put other values in the context; do not print those unchecked.
	if raw := logging.GetRequestID(t.ctx); len(raw) == 36 {
		if id, err := uuid.Parse(raw); err == nil && id.Version() == 7 && id.String() == raw {
			t.logger = t.logger.WithField("request_id", raw)
		}
	}
	return t.logger
}

func (t *vertexRegionTraceFork) paygoSuffix() string {
	var b strings.Builder
	if t.paygoTier != "" && (t.paygoTier != vertexlocations.PayGoTierStandardFork || t.escalated) {
		fmt.Fprintf(&b, " paygo_tier=%s", t.paygoTier)
	}
	if t.escalated {
		b.WriteString(" escalated=true")
	}
	return b.String()
}

func (t *vertexRegionTraceFork) attempt(region string, phase, status int, result string) {
	if t == nil {
		return
	}
	t.attempts++
	t.lastRegion = region
	if !t.active && phase == 1 && region == t.primary && status >= 200 && status < 300 {
		return
	}
	t.active = true
	primary := sanitizeVertexRegionLogLocationFork(t.primary)
	safeRegion := sanitizeVertexRegionLogLocationFork(region)
	fields := log.Fields{
		"region": safeRegion, "phase": phase, "attempt": t.attempts, "status": status, "result": result,
	}
	if t.paygoTier != "" && (t.paygoTier != vertexlocations.PayGoTierStandardFork || t.escalated) {
		fields["paygo_tier"] = t.paygoTier
	}
	if t.escalated {
		fields["escalated"] = true
	}
	msg := fmt.Sprintf("vertex regional HTTP attempt primary_region=%s region=%s phase=%d attempt=%d status=%d result=%s%s",
		primary, safeRegion, phase, t.attempts, status, result, t.paygoSuffix())
	t.entry().WithFields(fields).Info(msg)
}

func (t *vertexRegionTraceFork) skip(region string, phase int, reason string) {
	if t == nil {
		return
	}
	t.active = true
	primary := sanitizeVertexRegionLogLocationFork(t.primary)
	safeRegion := sanitizeVertexRegionLogLocationFork(region)
	msg := fmt.Sprintf("vertex regional candidate skipped primary_region=%s region=%s phase=%d",
		primary, safeRegion, phase)
	t.entry().WithFields(log.Fields{
		"region": safeRegion, "phase": phase, "reason": reason,
	}).Info(msg)
}

func (t *vertexRegionTraceFork) finish(reason string, status int) {
	if t == nil || !t.active {
		return
	}
	fields := log.Fields{
		"reason": reason, "attempts": t.attempts, "status": status,
	}
	if t.paygoTier != "" && (t.paygoTier != vertexlocations.PayGoTierStandardFork || t.escalated) {
		fields["paygo_tier"] = t.paygoTier
	}
	if t.escalated {
		fields["escalated"] = true
	}
	entry := t.entry().WithFields(fields)
	var b strings.Builder
	fmt.Fprintf(&b, "vertex regional routing finished primary_region=%s attempts=%d status=%d",
		sanitizeVertexRegionLogLocationFork(t.primary), t.attempts, status)
	if t.lastRegion != "" {
		safeLast := sanitizeVertexRegionLogLocationFork(t.lastRegion)
		entry = entry.WithField("last_region", safeLast)
		fmt.Fprintf(&b, " last_region=%s", safeLast)
	}
	b.WriteString(t.paygoSuffix())
	msg := b.String()
	if status >= 200 && status < 300 {
		entry.Info(msg)
	} else {
		entry.Warn(msg)
	}
}

// observeVertexPayGoUsageFork emits a structured warning when a Priority PayGo
// request is served by Vertex as Standard PayGo (trafficType == ON_DEMAND).
// Ordinary requests and matching traffic types emit no extra log.
func observeVertexPayGoUsageFork(ctx context.Context, req *http.Request, model string, detail usage.Detail) {
	if req == nil {
		return
	}
	requestedTier := strings.ToLower(strings.TrimSpace(req.Header.Get(vertexLLMSharedRequestTypeHeaderFork)))
	if requestedTier != vertexlocations.PayGoTierPriorityFork {
		return
	}
	actual := strings.TrimSpace(detail.UpstreamServiceTier)
	if actual == "" {
		actual = strings.TrimSpace(detail.ResponseServiceTier)
	}
	if !strings.EqualFold(actual, "ON_DEMAND") {
		return
	}
	fields := log.Fields{
		"requested_tier":      requestedTier,
		"actual_traffic_type": actual,
	}
	if len(model) <= 128 && strings.HasPrefix(model, "gemini-") && strings.IndexFunc(model, func(c rune) bool {
		return !(c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || c == '-' || c == '.')
	}) < 0 {
		fields["model"] = model
	}
	if raw := logging.GetRequestID(ctx); len(raw) == 36 {
		if id, err := uuid.Parse(raw); err == nil && id.Version() == 7 && id.String() == raw {
			fields["request_id"] = raw
		}
	}
	log.WithFields(fields).Warnf("vertex paygo priority downgraded to standard requested_tier=%s actual_traffic_type=%s", requestedTier, actual)
}

package jobs

import (
	"context"
	"fmt"
	"strconv"

	"github.com/idsproject/emma/internal/cable"
	"github.com/idsproject/emma/internal/services/submission"
)

// streamName is ApplicationCable::Channel#stream_name.
func streamName(base string, sub *cable.Subscription) string {
	if sub.StreamID == "" {
		return base
	}
	return base + "_" + sub.StreamID
}

// subscribed is ApplicationCable::Channel#subscribed: only users who may
// get job results subscribe.
func subscribed(sub *cable.Subscription) bool {
	return sub.User.Can != nil && sub.User.Can("get_job_result", "manifest")
}

func stringList(v any) []string {
	l, _ := v.([]any)
	out := []string{}
	for _, e := range l {
		if s, ok := e.(string); ok {
			out = append(out, s)
		}
	}
	return out
}

// LookupChannel is app/channels/lookup_channel.rb.
type LookupChannel struct{ Deps *BulkDeps }

// Subscribed implements cable.Channel.
func (c LookupChannel) Subscribed(_ context.Context, sub *cable.Subscription) (string, bool) {
	return streamName(LookupStream, sub), subscribed(sub)
}

// Perform implements cable.Channel (lookup_request).
func (c LookupChannel) Perform(ctx context.Context, sub *cable.Subscription, action string, data map[string]any) {
	if action != LookupStream {
		c.Deps.logWarn("lookup channel: unknown action", "action", action)
		return
	}
	src := data
	if r, ok := data["request"].(map[string]any); ok {
		src = r
	}
	if err := c.Deps.StartLookup(context.WithoutCancel(ctx), sub.User, sub.Stream,
		stringList(src["ids"]), stringList(src["query"]), stringList(src["limit"])); err != nil {
		c.Deps.logWarn("lookup request failed", "err", err)
	}
}

// SubmitChannel is app/channels/submit_channel.rb.
type SubmitChannel struct {
	Deps *BulkDeps
	// Authorized reports whether the user may submit the manifest's items
	// (the manifest owner or a member of the owner's organization).
	Authorized func(ctx context.Context, user cable.User, manifestID string) bool
}

// Subscribed implements cable.Channel.
func (c SubmitChannel) Subscribed(_ context.Context, sub *cable.Subscription) (string, bool) {
	return streamName(SubmitStream, sub), subscribed(sub)
}

// Perform implements cable.Channel (submission_request,
// submission_control).
func (c SubmitChannel) Perform(ctx context.Context, sub *cable.Subscription, action string, data map[string]any) {
	switch action {
	case "submission_request":
		if sim, _ := data["simulation"].(bool); sim {
			c.Deps.logWarn("submission request rejected", "err", submission.ErrSimulation)
			return
		}
		req := submission.Request{}
		switch m := data["manifest_id"].(type) {
		case string:
			req.ManifestID = m
		case map[string]any:
			req.ManifestID = fmt.Sprint(m["id"])
		}
		l, _ := data["items"].([]any)
		for _, e := range l {
			var id int64
			switch x := e.(type) {
			case string:
				id, _ = strconv.ParseInt(x, 10, 64)
			case float64:
				id = int64(x)
			}
			req.Items = append(req.Items, id)
		}
		if c.Authorized != nil && !c.Authorized(ctx, sub.User, req.ManifestID) {
			c.Deps.logWarn("submission request not authorized", "user", sub.User.ID, "manifest", req.ManifestID)
			return
		}
		if err := c.Deps.StartSubmission(context.WithoutCancel(ctx), sub.User, sub.Stream, req); err != nil {
			c.Deps.logWarn("submission request failed", "err", err)
		}
	case "submission_control":
		// SubmissionService::ControlRequest always raises "not implemented"
		// in the Rails application; no reply is sent.
		c.Deps.logWarn("submission_control: not implemented", "command", data["command"])
	default:
		c.Deps.logWarn("submit channel: unknown action", "action", action)
	}
}

func (d *BulkDeps) logWarn(msg string, args ...any) {
	if d != nil && d.Logger != nil {
		d.Logger.Warn(msg, args...)
	}
}

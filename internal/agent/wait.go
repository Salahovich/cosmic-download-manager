package agent

import (
	"context"
	"fmt"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

const (
	// Many apps give up on a tool after a minute.
	usualWait = 45
	mostWait  = 1800
)

type waitInput struct {
	IDs     []string `json:"ids" jsonschema:"ids of the downloads"`
	Seconds int      `json:"seconds,omitempty" jsonschema:"longest time to wait, 45 unless given, at most 1800. Many apps end a tool call after 60 seconds, so only give more when yours does not"`
}

// wait looks at the downloads again and again, and tells the app how far they
// are. Cosmic does not have to remember who waits.
func (s *Server) wait(ctx context.Context, call *mcp.CallToolRequest, in waitInput) (*mcp.CallToolResult, downloads, error) {
	if in.Seconds <= 0 {
		in.Seconds = usualWait
	}
	end := time.After(time.Duration(min(in.Seconds, mostWait)) * time.Second)
	last := -1.0
	for {
		reply, err := s.pass(ctx, call, Request{Do: Status, IDs: in.IDs})
		if err != nil {
			return nil, outcome(reply, ""), err
		}
		settled := true
		for _, item := range reply.Items {
			settled = settled && item.State.Settled()
		}
		if settled {
			return nil, outcome(reply, noteOf(reply.Items)), nil
		}
		if token := call.Params.GetProgressToken(); token != nil {
			// It may only grow, and a new size can make a part smaller.
			if done, message := progressOf(reply.Items); done > last {
				last = done
				_ = call.Session.NotifyProgress(ctx, &mcp.ProgressNotificationParams{
					ProgressToken: token, Progress: done, Total: 100, Message: message,
				})
			}
		}
		select {
		case <-time.After(s.pause):
		case <-end:
			return nil, outcome(reply, waitingFor(reply.Items)), nil
		case <-ctx.Done():
			return nil, outcome(reply, ""), ctx.Err()
		}
	}
}

func progressOf(items []Item) (percent float64, message string) {
	var received, size, speed int64
	for _, item := range items {
		received, size, speed = received+item.Received, size+item.Size, speed+item.Speed
	}
	if size > 0 {
		percent = min(float64(received)/float64(size)*100, 100)
	}
	for _, item := range items {
		if item.State == Asking {
			return percent, "Waiting for the user to answer in Cosmic"
		}
	}
	return percent, fmt.Sprintf("%.0f%% at %.1f MB/s", percent, float64(speed)/(1<<20))
}

// waitingFor is for an agent whose time is up.
func waitingFor(items []Item) string {
	var longest int64
	for _, item := range items {
		if item.State == Asking {
			return "The user has not answered yet. Tell them that Cosmic is asking, instead of waiting again and again."
		}
		longest = max(longest, item.Left)
	}
	if longest > 0 {
		return fmt.Sprintf("Not finished yet, about %s left. The downloads go on without you.", (time.Duration(longest) * time.Second).String())
	}
	return "Not finished yet. The downloads go on without you."
}

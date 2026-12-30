package agent

import (
	"context"
	"errors"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

type inspectInput struct {
	URL    string `json:"url" jsonschema:"http, https or magnet link"`
	Inside bool   `json:"look_inside,omitempty" jsonschema:"also list the files in a zip, 7z, rar or iso archive without downloading it"`
}

type findInput struct {
	URL   string `json:"url" jsonschema:"the web page"`
	Depth string `json:"depth,omitempty" jsonschema:"page for only this page (default), linked for the pages it links to as well, site for the whole website"`
}

type downloadInput struct {
	Files    []Wanted `json:"files" jsonschema:"what to download, at most 100"`
	Folder   string   `json:"folder,omitempty" jsonschema:"absolute path of the folder to save in; leave out for the user's download folder. Another folder is always shown to the user first"`
	Group    string   `json:"group,omitempty" jsonschema:"name that keeps two or more files together in the list"`
	StartAt  string   `json:"start_at,omitempty" jsonschema:"when to start, as RFC 3339 such as 2027-01-31T22:00:00+01:00; leave out for now"`
	OneByOne bool     `json:"one_by_one,omitempty" jsonschema:"download them one after another, when nothing else runs"`
}

type listInput struct {
	State string `json:"state,omitempty" jsonschema:"only those in this state, such as downloading, finished, failed or waiting_for_person"`
	Limit int    `json:"limit,omitempty" jsonschema:"at most this many, newest first; 25 unless given, never more than 100"`
}

type changeInput struct {
	IDs     []string `json:"ids" jsonschema:"ids of the downloads"`
	Action  string   `json:"action" jsonschema:"pause, resume (also tries a failed one again), start_now or snooze"`
	StartAt string   `json:"start_at,omitempty" jsonschema:"for snooze: when to go on, as RFC 3339"`
}

type idsInput struct {
	IDs []string `json:"ids" jsonschema:"ids of the downloads"`
}

type showInput struct {
	ID string `json:"id,omitempty" jsonschema:"a download to point at; leave out to only open the window"`
}

// downloads is what most tools return.
type downloads struct {
	Downloads []Item `json:"downloads"`
	All       int    `json:"all,omitempty" jsonschema:"how many there are, when these are only some of them"`
	Note      string `json:"note,omitempty"`
}

func outcome(reply Reply, note string) downloads {
	if reply.Items == nil {
		reply.Items = []Item{}
	}
	return downloads{Downloads: reply.Items, All: reply.All, Note: note}
}

func (s *Server) addTools(server *mcp.Server) {
	reads := func(title string, open bool) *mcp.ToolAnnotations {
		return &mcp.ToolAnnotations{Title: title, ReadOnlyHint: true, OpenWorldHint: &open}
	}
	acts := func(title string, destroys, open bool) *mcp.ToolAnnotations {
		return &mcp.ToolAnnotations{Title: title, DestructiveHint: &destroys, OpenWorldHint: &open}
	}

	mcp.AddTool(server, &mcp.Tool{
		Name:        "inspect_link",
		Description: "Find out what is behind a link without downloading it: name, size and kind of a file, the qualities of a video, the videos of a playlist, or the files in a torrent.",
		Annotations: reads("Inspect a link", true),
	}, func(ctx context.Context, call *mcp.CallToolRequest, in inspectInput) (*mcp.CallToolResult, linkFacts, error) {
		reply, err := s.pass(ctx, call, Request{Do: Inspect, Link: in.URL, Inside: in.Inside})
		if err != nil || reply.Info == nil {
			return nil, linkFacts{}, err
		}
		return nil, factsOf(*reply.Info), nil
	})

	mcp.AddTool(server, &mcp.Tool{
		Name:        "find_files",
		Description: "List the files that a web page links to, such as all PDFs or images on it. Nothing is downloaded.",
		Annotations: reads("Find files on a page", true),
	}, func(ctx context.Context, call *mcp.CallToolRequest, in findInput) (*mcp.CallToolResult, foundFiles, error) {
		reply, err := s.pass(ctx, call, Request{Do: Find, Link: in.URL, Depth: in.Depth})
		if err != nil || reply.Found == nil {
			return nil, foundFiles{Files: []foundFile{}}, err
		}
		return nil, filesOf(*reply.Found), nil
	})

	mcp.AddTool(server, &mcp.Tool{
		Name:        "download",
		Description: "Download files, videos, playlists' videos, torrents or magnet links with Cosmic. Returns at once with one entry for each file. The user may be asked first in a window of Cosmic; the state is then waiting_for_person.",
		Annotations: acts("Download with Cosmic", false, true),
	}, func(ctx context.Context, call *mcp.CallToolRequest, in downloadInput) (*mcp.CallToolResult, downloads, error) {
		at, err := timeOf(in.StartAt)
		if err != nil {
			return nil, outcome(Reply{}, ""), err
		}
		reply, err := s.pass(ctx, call, Request{
			Do: Download, Wanted: in.Files, Folder: in.Folder, Group: in.Group, StartAt: at, OneByOne: in.OneByOne,
		})
		return nil, outcome(reply, noteOf(reply.Items)), err
	})

	mcp.AddTool(server, &mcp.Tool{
		Name:        "list_downloads",
		Description: "List downloads with their state, progress and, when finished, the path of the file. Shows those that AI agents asked for, or all of them if the user allows that.",
		Annotations: reads("List downloads", false),
	}, func(ctx context.Context, call *mcp.CallToolRequest, in listInput) (*mcp.CallToolResult, downloads, error) {
		reply, err := s.pass(ctx, call, Request{Do: List, Only: in.State, Most: in.Limit})
		return nil, outcome(reply, ""), err
	})

	mcp.AddTool(server, &mcp.Tool{
		Name:        "wait_for_downloads",
		Description: "Wait until downloads are finished, failed or declined, and return their state. Only use it when you need the files to go on. When the time is up it returns how far they are; call it again to wait longer.",
		Annotations: reads("Wait for downloads", false),
	}, s.wait)

	mcp.AddTool(server, &mcp.Tool{
		Name:        "change_downloads",
		Description: "Pause, resume, start or snooze downloads that are not finished.",
		Annotations: acts("Change downloads", false, false),
	}, func(ctx context.Context, call *mcp.CallToolRequest, in changeInput) (*mcp.CallToolResult, downloads, error) {
		at, err := timeOf(in.StartAt)
		if err != nil {
			return nil, outcome(Reply{}, ""), err
		}
		reply, err := s.pass(ctx, call, Request{Do: Change, IDs: in.IDs, Change: in.Action, StartAt: at})
		return nil, outcome(reply, ""), err
	})

	mcp.AddTool(server, &mcp.Tool{
		Name:        "cancel_downloads",
		Description: "Cancel downloads that are not finished and delete what was loaded of them, or take back a question that the user has not answered yet. Finished files always stay.",
		Annotations: acts("Cancel downloads", true, false),
	}, func(ctx context.Context, call *mcp.CallToolRequest, in idsInput) (*mcp.CallToolResult, downloads, error) {
		reply, err := s.pass(ctx, call, Request{Do: Cancel, IDs: in.IDs})
		return nil, outcome(reply, ""), err
	})

	mcp.AddTool(server, &mcp.Tool{
		Name:        "show_cosmic",
		Description: "Open the window of Cosmic, so that the user can see the downloads. Only when the user wants to see them.",
		Annotations: acts("Show Cosmic", false, false),
	}, func(ctx context.Context, call *mcp.CallToolRequest, in showInput) (*mcp.CallToolResult, downloads, error) {
		request := Request{Do: Show}
		if in.ID != "" {
			request.IDs = []string{in.ID}
		}
		reply, err := s.pass(ctx, call, request)
		return nil, outcome(reply, "The window of Cosmic is open."), err
	})
}

// timeOf returns nothing for an empty text.
func timeOf(text string) (*int64, error) {
	if text == "" {
		return nil, nil
	}
	at, err := time.Parse(time.RFC3339, text)
	if err != nil {
		return nil, errors.New("start_at has to be a time like 2027-01-31T22:00:00+01:00.")
	}
	return new(at.UnixMilli()), nil
}

// noteOf tells the agent what comes next.
func noteOf(items []Item) string {
	asking, refused := false, false
	for _, item := range items {
		asking = asking || item.State == Asking
		refused = refused || item.State == Refused
	}
	switch {
	case asking && refused:
		return "Cosmic is asking the user about some of these. The refused ones were not shown to them; see their problem."
	case asking:
		return "Cosmic is asking the user in a window. Tell them, and use wait_for_downloads if you need the answer."
	case refused:
		return "The refused ones were not downloaded; see their problem."
	}
	return ""
}

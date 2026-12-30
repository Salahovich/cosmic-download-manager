package agent

import (
	"context"
	"encoding/json"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/Salahovich/cosmic-download-manager/internal/model"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// connect puts an app and Cosmic on the two sides of a server.
func connect(t *testing.T, answer func(context.Context, Request) Reply, options *mcp.ClientOptions) (*Server, *mcp.ClientSession) {
	t.Helper()
	// The path of a socket cannot be long.
	folder, err := os.MkdirTemp("", "cos")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(folder) })
	if answer != nil {
		listener, err := Listen(folder, answer)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = listener.Close() })
	}
	s := New(folder, "cursor")
	s.pause = time.Millisecond
	here, there := mcp.NewInMemoryTransports()
	if _, err := s.server("1.2.3").Connect(t.Context(), here, nil); err != nil {
		t.Fatal(err)
	}
	session, err := mcp.NewClient(&mcp.Implementation{Name: "claude-code", Version: "1"}, options).Connect(t.Context(), there, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = session.Close() })
	return s, session
}

func call(t *testing.T, session *mcp.ClientSession, params *mcp.CallToolParams, into any) (problem string) {
	t.Helper()
	result, err := session.CallTool(t.Context(), params)
	if err != nil {
		t.Fatal(err)
	}
	text := ""
	for _, content := range result.Content {
		if part, ok := content.(*mcp.TextContent); ok {
			text += part.Text
		}
	}
	if result.IsError {
		return text
	}
	if err := json.Unmarshal([]byte(text), into); err != nil {
		t.Fatal(err, text)
	}
	return ""
}

func TestEveryToolSaysWhatItIs(t *testing.T) {
	_, session := connect(t, nil, nil)
	list, err := session.ListTools(t.Context(), nil)
	if err != nil {
		t.Fatal(err)
	}
	reads := map[string]bool{"inspect_link": true, "find_files": true, "list_downloads": true, "wait_for_downloads": true}
	for _, tool := range list.Tools {
		if tool.Description == "" || tool.Annotations == nil || tool.Annotations.Title == "" || tool.Annotations.ReadOnlyHint != reads[tool.Name] {
			t.Errorf("%s: %+v", tool.Name, tool.Annotations)
		}
	}
	if len(list.Tools) != 8 || !strings.Contains(session.InitializeResult().Instructions, "waiting_for_person") {
		t.Error("something is missing:", len(list.Tools))
	}
}

func TestPassesDownloadsOn(t *testing.T) {
	var got Request
	_, session := connect(t, func(_ context.Context, request Request) Reply {
		if request.Do == Download {
			got = request
			return Reply{Items: []Item{{ID: "ask-1", State: Asking}}}
		}
		return Reply{}
	}, nil)
	var out downloads
	problem := call(t, session, &mcp.CallToolParams{Name: "download", Arguments: map[string]any{
		"files":    []any{map[string]any{"url": "https://a.com/ü.zip", "files": []int{2}}},
		"start_at": "2030-01-02T03:04:05Z",
	}}, &out)
	if problem != "" || len(out.Downloads) != 1 || out.Downloads[0].ID != "ask-1" || !strings.Contains(out.Note, "asking the user") {
		t.Errorf("%s %+v", problem, out)
	}
	if got.Agent != "Claude Code" || got.Wanted[0].URL != "https://a.com/ü.zip" || got.Wanted[0].Files[0] != 2 || *got.StartAt != 1893553445000 {
		t.Errorf("got %+v", got)
	}
	problem = call(t, session, &mcp.CallToolParams{Name: "download", Arguments: map[string]any{
		"files": []any{map[string]any{"url": "https://a.com/b"}}, "start_at": "tomorrow",
	}}, &out)
	if !strings.Contains(problem, "start_at") {
		t.Error("the time was taken:", problem)
	}
}

func TestProblemsReachTheAgent(t *testing.T) {
	_, session := connect(t, func(_ context.Context, request Request) Reply {
		return Reply{Problem: "The user has turned this off."}
	}, nil)
	if problem := call(t, session, &mcp.CallToolParams{Name: "list_downloads"}, nil); problem != "The user has turned this off." {
		t.Errorf("got %q", problem)
	}
	_, alone := connect(t, nil, nil)
	params := &mcp.CallToolParams{Name: "wait_for_downloads", Arguments: map[string]any{"ids": []string{"1"}}}
	if problem := call(t, alone, params, nil); !strings.Contains(problem, "was closed") {
		t.Errorf("got %q", problem)
	}
}

func TestWaitsAndTellsHowFarItIs(t *testing.T) {
	size, looks := int64(100), 0
	steps := []Item{
		{ID: "ask-1", State: Asking},
		{ID: "7", Question: "ask-1", State: Downloading, Size: size, Received: 40, Left: 60},
		{ID: "7", Question: "ask-1", State: Checking, Size: size, Received: 100},
		{ID: "7", Question: "ask-1", State: Finished, Size: size, Received: 100, Path: `C:\a.zip`},
	}
	seen := make(chan string, 10)
	_, session := connect(t, func(_ context.Context, request Request) Reply {
		if request.Do != Status {
			return Reply{}
		}
		looks++
		return Reply{Items: []Item{steps[min(looks, len(steps))-1]}}
	}, &mcp.ClientOptions{ProgressNotificationHandler: func(_ context.Context, r *mcp.ProgressNotificationClientRequest) {
		seen <- r.Params.Message
	}})
	params := &mcp.CallToolParams{Name: "wait_for_downloads", Arguments: map[string]any{"ids": []string{"ask-1"}}}
	params.SetProgressToken("p")
	var out downloads
	if problem := call(t, session, params, &out); problem != "" || out.Downloads[0].State != Finished || out.Downloads[0].Path == "" {
		t.Errorf("%s %+v", problem, out)
	}
	for _, want := range []string{"Waiting for the user", "40%", "100%"} {
		select {
		case got := <-seen:
			if !strings.Contains(got, want) {
				t.Errorf("%q instead of %q", got, want)
			}
		case <-time.After(5 * time.Second):
			t.Fatal("nothing said", want)
		}
	}
	looks = 1
	steps = steps[:2]
	params = &mcp.CallToolParams{Name: "wait_for_downloads", Arguments: map[string]any{"ids": []string{"7"}, "seconds": 1}}
	if problem := call(t, session, params, &out); problem != "" || !strings.Contains(out.Note, "1m0s left") {
		t.Errorf("%s %+v", problem, out)
	}
}

func TestFactsStayShort(t *testing.T) {
	info := model.LinkInfo{URL: "u", Torrent: true}
	for index := range 1000 {
		info.Files = append(info.Files, model.TorrentFile{Index: index, Path: "a"})
	}
	if facts := factsOf(info); len(facts.Files) != mostEntries || facts.All != 1000 {
		t.Errorf("%d of %d", len(facts.Files), facts.All)
	}
}

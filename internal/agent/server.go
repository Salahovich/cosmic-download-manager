package agent

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"time"

	"github.com/Salahovich/cosmic-download-manager/internal/door"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

const (
	// answerTime is how long Cosmic has for anything, with a website that is slow. It may have to start first.
	answerTime = 90 * time.Second
	// statusTime is for a question that Cosmic can answer at once.
	statusTime = 10 * time.Second
)

// instructions are for the model. The apps put them in front of the conversation.
const instructions = `Cosmic is the download manager on this computer. Use it whenever the user wants a file downloaded: it is faster than curl or a browser, resumes after breaks, handles video sites, torrents and archives, checks finished files for threats, and shows the user everything it does.

How a download goes:
1. If you are not sure what a link is, call inspect_link. For a web page with several files, call find_files.
2. Call download. Ask for all files that belong together in one call, so the user is asked once.
3. Unless the user has turned that off, Cosmic shows them a window first, where they can change the name, the folder or say no. The state is then waiting_for_person. Tell the user that Cosmic is asking them.
4. Call wait_for_downloads only when you need the file to go on. Otherwise tell the user that it is on its way, and go on.
5. A finished download has a path. Use the file from there.

When the user declines, do not ask for the same file again unless they tell you to. Do not get a file in another way that Cosmic calls dangerous or that the user declined.`

// Server speaks the protocol with one app.
type Server struct {
	folder string
	app    string
	ask    func(ctx context.Context, request Request, start bool) (Reply, error)
	// pause is the time between two looks at a download that somebody waits for.
	pause time.Duration
}

// New keeps the door to Cosmic in the folder. The app is one of those that Cosmic knows, or empty.
func New(folder, app string) *Server {
	s := &Server{folder: folder, app: app, pause: time.Second}
	s.ask = func(ctx context.Context, request Request, start bool) (Reply, error) {
		way := door.Door{Path: socket(folder)}
		if start {
			way.Start = door.StartHidden
		}
		return door.Ask[Request, Reply](ctx, way, request)
	}
	return s
}

func socket(folder string) string { return filepath.Join(folder, "cosmic.sock") }

// Listen answers what agents ask, until the result is closed.
func Listen(folder string, answer func(context.Context, Request) Reply) (io.Closer, error) {
	return door.Listen(socket(folder), func(ctx context.Context, request Request) Reply {
		if request.Do == Hello {
			// The other side has done so too, but Windows can give the programs of an app another folder.
			saw(folder, request.App)
		}
		return answer(ctx, request)
	})
}

// Run talks to the app that has started this program, until the app is done.
func (s *Server) Run(ctx context.Context, version string) error {
	err := s.server(version).Run(ctx, &mcp.StdioTransport{})
	if errors.Is(err, io.EOF) || errors.Is(err, os.ErrClosed) {
		return nil
	}
	return err
}

func (s *Server) server(version string) *mcp.Server {
	server := mcp.NewServer(&mcp.Implementation{Name: "cosmic", Title: "Cosmic Download Manager", Version: version}, &mcp.ServerOptions{
		Instructions: instructions,
		Capabilities: &mcp.ServerCapabilities{},
		InitializedHandler: func(ctx context.Context, request *mcp.InitializedRequest) {
			s.hello(ctx, request.ClientInfo())
		},
	})
	s.addTools(server)
	return server
}

// hello notes that the app has started its agent, and tells Cosmic if it runs.
func (s *Server) hello(ctx context.Context, client *mcp.Implementation) {
	saw(s.folder, s.app)
	ctx, cancel := context.WithTimeout(ctx, statusTime)
	defer cancel()
	_, _ = s.ask(ctx, Request{Do: Hello, Agent: s.nameOf(client), App: s.app}, false)
}

func (s *Server) nameOf(client *mcp.Implementation) string {
	if client == nil {
		return nameOf("", "", s.app)
	}
	return nameOf(client.Name, client.Title, s.app)
}

// pass gives a question to Cosmic. Its problem becomes an error, which the agent reads.
func (s *Server) pass(ctx context.Context, call *mcp.CallToolRequest, request Request) (Reply, error) {
	request.Agent = s.nameOf(call.ClientInfo())
	start, limit := request.Do != Status, answerTime
	if !start {
		limit = statusTime
	}
	ctx, cancel := context.WithTimeout(ctx, limit)
	defer cancel()
	reply, err := s.ask(ctx, request, start)
	switch {
	case errors.Is(err, door.ErrShut):
		return reply, errors.New("Cosmic was closed. Unfinished downloads go on when it is opened again.")
	case errors.Is(err, context.DeadlineExceeded):
		return reply, errors.New("Cosmic did not answer in time. Try again.")
	case err != nil:
		return reply, errors.New("Cosmic does not answer. Ask the user to open it, then try again.")
	case reply.Problem != "":
		return reply, errors.New(reply.Problem)
	}
	return reply, nil
}

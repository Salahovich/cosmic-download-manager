package browser

import (
	"context"
	"errors"
	"io"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/Salahovich/cosmic-download-manager/extension"
	"github.com/Salahovich/cosmic-download-manager/internal/door"
)

const (
	// Cosmic has this long to start, and then to answer.
	startTime  = 15 * time.Second
	answerTime = 25 * time.Second
)

// Bridge knows where browsers and Cosmic meet on this computer.
type Bridge struct {
	folder string
	host   string
	// start runs Cosmic in the tray.
	start func() error

	mu sync.Mutex
	// icons has those of the programs that were read already.
	icons map[string]string
}

func (b *Bridge) icon(program string) string {
	b.mu.Lock()
	defer b.mu.Unlock()
	icon, known := b.icons[program]
	if !known {
		icon = iconOf(program)
		b.icons[program] = icon
	}
	return icon
}

// New keeps its files in a folder of its own. Host is the name that browsers know Cosmic by.
func New(folder, host string) *Bridge {
	return &Bridge{folder: folder, host: host, start: door.StartHidden, icons: map[string]string{}}
}

// StartedByBrowser tells from the arguments of the program whether a browser has a question.
func StartedByBrowser(args []string) bool {
	if len(args) == 0 {
		return false
	}
	// Firefox gives the path of the manifest first, and then the extension.
	return strings.HasPrefix(args[0], "chrome-extension://") || len(args) > 1 && args[1] == extension.FirefoxID
}

func (b *Bridge) socket() string { return filepath.Join(b.folder, "cosmic.sock") }

// Pass reads the question of the browser, passes it on, and writes the answer.
func (b *Bridge) Pass(in io.Reader, out io.Writer) error {
	var request Request
	if err := door.Read(in, mostAsked, &request); err != nil {
		return err
	}
	b.saw(request.Browser)
	reply, err := b.ask(request)
	if err != nil {
		reply = Reply{Reason: "Cosmic does not answer. Open it and try again."}
	}
	return door.Write(out, reply)
}

func (b *Bridge) ask(request Request) (Reply, error) {
	way := door.Door{Path: b.socket(), Start: b.start}
	if request.Type == Hello || request.Type == Status {
		way.Start = nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), startTime+answerTime)
	defer cancel()
	reply, err := door.Ask[Request, Reply](ctx, way, request)
	if errors.Is(err, door.ErrShut) {
		return Reply{OK: true}, nil
	}
	return reply, err
}

// Listen answers what browsers ask, until the result is closed.
func (b *Bridge) Listen(answer func(Request) Reply) (io.Closer, error) {
	return door.Listen(b.socket(), func(_ context.Context, request Request) Reply {
		reply := Reply{Reason: "These are too many links at once."}
		if len(request.Links) <= mostLinks {
			reply = answer(request)
		}
		reply.Running = true
		return reply
	})
}

package browser

import (
	"errors"
	"io"
	"log"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/Salahovich/cosmic-download-manager/extension"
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
	return &Bridge{folder: folder, host: host, start: startHidden, icons: map[string]string{}}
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
	if err := read(in, mostAsked, &request); err != nil {
		return err
	}
	b.saw(request.Browser)
	reply, err := b.ask(request)
	if err != nil {
		reply = Reply{Reason: "Cosmic does not answer. Open it and try again."}
	}
	return write(out, reply)
}

func (b *Bridge) ask(request Request) (Reply, error) {
	quiet := request.Type == Hello || request.Type == Status
	conn, err := net.Dial("unix", b.socket())
	if err != nil {
		if quiet {
			return Reply{OK: true}, nil
		}
		if err := b.start(); err != nil {
			return Reply{}, err
		}
		for limit := time.Now().Add(startTime); err != nil; conn, err = net.Dial("unix", b.socket()) {
			if time.Now().After(limit) {
				return Reply{}, err
			}
			time.Sleep(100 * time.Millisecond)
		}
	}
	defer conn.Close()
	if !quiet {
		allowForeground()
	}
	_ = conn.SetDeadline(time.Now().Add(answerTime))
	if err := write(conn, request); err != nil {
		return Reply{}, err
	}
	var reply Reply
	err = read(conn, mostAnswered, &reply)
	return reply, err
}

// Listen answers what browsers ask, until the result is closed.
func (b *Bridge) Listen(answer func(Request) Reply) (io.Closer, error) {
	if err := os.MkdirAll(b.folder, 0o700); err != nil {
		return nil, err
	}
	// It is still there when Cosmic did not end well. Only one Cosmic runs at a time.
	if err := os.Remove(b.socket()); err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	listener, err := net.Listen("unix", b.socket())
	if err != nil {
		return nil, err
	}
	go func() {
		for {
			conn, err := listener.Accept()
			if errors.Is(err, net.ErrClosed) {
				return
			}
			if err != nil {
				log.Println("could not listen to browsers:", err)
				time.Sleep(time.Second)
				continue
			}
			go serve(conn, answer)
		}
	}()
	return listener, nil
}

func serve(conn net.Conn, answer func(Request) Reply) {
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(answerTime))
	var request Request
	if read(conn, mostAsked, &request) != nil {
		return
	}
	reply := Reply{Running: true, Reason: "These are too many links at once."}
	if len(request.Links) <= mostLinks {
		reply = answer(request)
		reply.Running = true
	}
	_ = write(conn, reply)
}

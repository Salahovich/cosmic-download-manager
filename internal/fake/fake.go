// Package fake stands in for yt-dlp and FFmpeg in tests. The test program runs
// itself in their place.
package fake

import (
	"fmt"
	"io"
	"net/http"
	"os"
	"slices"
	"strings"

	"github.com/Salahovich/cosmic-download-manager/internal/tools"
)

// Main has to be the first thing in TestMain.
func Main() {
	arguments := os.Args[1:]
	switch {
	case slices.Contains(arguments, "--dump-single-json"):
		os.Exit(read(arguments))
	case slices.Contains(arguments, "-hide_banner"):
		os.Exit(join(arguments))
	}
}

// Tools runs this test program instead of the real ones.
func Tools(folder string) *tools.Tools {
	return tools.Fixed(folder, tools.Paths{YtDlp: os.Args[0], Deno: "deno", FFmpeg: os.Args[0]})
}

// read asks the page itself what yt-dlp would say about it. A test server can
// therefore decide everything, and gets the arguments in a header.
func read(arguments []string) int {
	request, err := http.NewRequest(http.MethodGet, arguments[len(arguments)-1], nil)
	if err != nil {
		fmt.Fprintln(os.Stderr, "ERROR:", err)
		return 1
	}
	request.Header.Set("Arguments", strings.Join(arguments, " "))
	resp, err := http.DefaultClient.Do(request)
	if err != nil {
		fmt.Fprintln(os.Stderr, "ERROR:", err)
		return 1
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		io.Copy(os.Stderr, resp.Body)
		return 1
	}
	io.Copy(os.Stdout, resp.Body)
	return 0
}

// join puts all inputs one after another into the output.
func join(arguments []string) int {
	to, err := os.Create(strings.TrimPrefix(arguments[len(arguments)-1], "file:"))
	if err != nil {
		return 1
	}
	defer to.Close()
	for index, argument := range arguments {
		if argument != "-i" {
			continue
		}
		from, err := os.Open(strings.TrimPrefix(arguments[index+1], "file:"))
		if err != nil {
			return 1
		}
		io.Copy(to, from)
		from.Close()
	}
	return 0
}

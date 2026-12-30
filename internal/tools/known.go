package tools

import (
	"os/exec"
	"runtime"
	"strings"
)

// tool is a program that comes as a zip file from GitHub.
type tool struct {
	name string
	// url and sums are the zip file and the list with its SHA-256.
	url, sums string
	// file is the program inside the zip file, and keep tells what else to unpack.
	file string
	keep func(name string) bool
	// check are arguments that make the program say its version and end.
	check []string
	// size is about how large the zip file is, until the server says.
	size int64
	// found is a program that is on the computer already, or "".
	found func() string
}

func fromGitHub(repository, zipped, sums string) (string, string) {
	base := "https://github.com/" + repository + "/releases/latest/download/"
	return base + zipped, base + sums
}

// known has the programs for Windows. Other systems have to bring their own.
func known() []tool {
	everything := func(string) bool { return true }
	nothing := func() string { return "" }
	reader := tool{name: "yt-dlp", file: "yt-dlp.exe", check: []string{"--version"}, keep: everything, size: 24 << 20, found: nothing}
	reader.url, reader.sums = fromGitHub("yt-dlp/yt-dlp", "yt-dlp_win.zip", "SHA2-256SUMS")
	scripts := tool{name: "deno", file: "deno.exe", check: []string{"--version"}, keep: everything, size: 44 << 20, found: nothing}
	scripts.url, scripts.sums = fromGitHub("denoland/deno", "deno-x86_64-pc-windows-msvc.zip", "deno-x86_64-pc-windows-msvc.zip.sha256sum")
	joiner := tool{name: "ffmpeg", size: 95 << 20, check: []string{"-version"}, file: "ffmpeg-master-latest-win64-gpl-shared/bin/ffmpeg.exe", found: onPath("ffmpeg")}
	joiner.url, joiner.sums = fromGitHub("yt-dlp/FFmpeg-Builds", "ffmpeg-master-latest-win64-gpl-shared.zip", "checksums.sha256")
	joiner.keep = func(name string) bool {
		return strings.HasSuffix(name, "/bin/ffmpeg.exe") || strings.HasSuffix(name, ".dll") || strings.HasSuffix(name, "/LICENSE.txt")
	}
	if runtime.GOOS != "windows" {
		reader.found, scripts.found = onPath("yt-dlp"), onPath("deno")
	}
	return []tool{reader, scripts, joiner}
}

func onPath(name string) func() string {
	return func() string {
		found, err := exec.LookPath(name)
		if err != nil {
			return ""
		}
		return found
	}
}

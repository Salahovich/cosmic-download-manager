package video

import (
	"os"
	"strings"
	"testing"

	"github.com/Salahovich/cosmic-download-manager/internal/model"
)

func TestIsStream(t *testing.T) {
	t.Parallel()
	for _, one := range []struct {
		name, contentType string
		want              bool
	}{
		{"master.m3u8", "text/plain", true},
		{"list", "application/vnd.apple.mpegurl", true},
		{"list", "Application/Dash+XML", true},
		{"film.MPD", "", true},
		{"radio.m3u", "audio/x-mpegurl", false},
		{"film.mp4", "video/mp4", false},
	} {
		if IsStream(one.name, one.contentType) != one.want {
			t.Errorf("%s %s should be %v", one.name, one.contentType, one.want)
		}
	}
}

func TestAsksLikeTheBrowser(t *testing.T) {
	t.Parallel()
	r := &Reader{SignIn: func() string { return "firefox" }}
	access := &model.Access{Referrer: "https://films.example/one", Agent: "Browser/1", Cookies: []model.Cookie{
		{Name: "a", Value: "1", Domain: "cdn.example", HostOnly: true, Secure: true},
		{Name: "b", Value: "2", Domain: ".example", Path: "/x"},
		{Name: "bad", Value: "1\n.bank.example\tTRUE\t/\tFALSE\t0\tc\t3", Domain: ".example"},
	}}
	arguments, forget := r.signedIn("https://cdn.example/list.m3u8", access)
	told := strings.Join(arguments, " ")
	for _, want := range []string{"Referer:https://films.example/one", "Origin:https://films.example", "User-Agent:Browser/1", "--cookies "} {
		if !strings.Contains(told, want) {
			t.Errorf("%q is missing in %s", want, told)
		}
	}
	file := arguments[len(arguments)-1]
	text, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	want := "# Netscape HTTP Cookie File\ncdn.example\tFALSE\t/\tTRUE\t0\ta\t1\n.example\tTRUE\t/x\tFALSE\t0\tb\t2\n"
	if string(text) != want {
		t.Errorf("the file has %q", text)
	}
	forget()
	if _, err := os.Stat(file); err == nil {
		t.Error("the cookies are still there")
	}

	// The known sites have a setting for it.
	known, _ := r.signedIn("https://www.youtube.com/watch?v=1", access)
	if strings.Join(known, " ") != "--cookies-from-browser firefox" {
		t.Errorf("YouTube gets %v", known)
	}
}

package network

import (
	"net/http"
	"strings"
	"testing"
)

func TestOwnProxy(t *testing.T) {
	for _, test := range []struct{ address, user, want string }{
		{"proxy.example.com:8080", "", "http://proxy.example.com:8080"},
		{"socks5://127.0.0.1:9050", "", "socks5://127.0.0.1:9050"},
		{"socks://10.0.0.1:1080", "me", "socks5://me:secret@10.0.0.1:1080"},
		{" https://a:b@proxy.example.com/path ", "", "https://a:b@proxy.example.com"},
	} {
		proxy := Proxy{Mode: Own, Address: test.address, User: test.user, Password: "secret"}
		request, _ := http.NewRequest("GET", "https://example.org/file", nil)
		link, err := proxy.For(request)
		if err != nil || link.String() != test.want {
			t.Errorf("%q: got %v, %v", test.address, link, err)
		}
		if environment := strings.Join(proxy.Environment(), " "); !strings.Contains(environment, "HTTPS_PROXY="+test.want) {
			t.Errorf("%q: other programs get %q", test.address, environment)
		}
	}
	for _, address := range []string{"ftp://proxy", "http://", "a b"} {
		if (Proxy{Mode: Own, Address: address}).Check() == nil {
			t.Errorf("%q was taken", address)
		}
	}
	local, _ := http.NewRequest("GET", "http://192.168.1.5/file", nil)
	if link, err := (Proxy{Mode: Own, Address: "proxy:1"}).For(local); link != nil || err != nil {
		t.Errorf("a local address got %v, %v", link, err)
	}
}

func TestChooseAndBypass(t *testing.T) {
	const each = "http=a:80;https=b:443;socks=c:1080"
	for _, test := range []struct{ list, scheme, want string }{
		{"proxy:8080", "https", "http://proxy:8080"},
		{each, "http", "http://a:80"},
		{each, "https", "http://b:443"},
		{"socks=c:1080", "https", "socks5://c:1080"},
		{"one:1;two:2", "http", "http://one:1"},
	} {
		if link := choose(test.list, test.scheme); link == nil || link.String() != test.want {
			t.Errorf("%q for %s: got %v", test.list, test.scheme, link)
		}
	}
	if choose("", "http") != nil {
		t.Error("nothing became a proxy")
	}
	const list = "*.example.com;192.168.*;<local>"
	for host, want := range map[string]bool{"files.example.com": true, "192.168.1.2": true, "router": true, "example.org": false} {
		if bypassed(host, list) != want {
			t.Errorf("%s: want %v", host, want)
		}
	}
}

func TestIsLocal(t *testing.T) {
	for host, want := range map[string]bool{
		"localhost": true, "127.0.0.1": true, "::1": true, "10.1.2.3": true, "nas.local": true, "nas": true,
		"example.org": false, "8.8.8.8": false,
	} {
		if IsLocal(host) != want {
			t.Errorf("%s: want %v", host, want)
		}
	}
}

// What the answers are depends on the computer, but asking must work on all of them.
func TestAskSystem(t *testing.T) {
	request, _ := http.NewRequest("GET", "https://example.org/", nil)
	link, err := Proxy{Mode: System}.For(request)
	t.Log("offline:", Offline(), "proxy:", link, err)
	if err != nil {
		t.Error(err)
	}
}

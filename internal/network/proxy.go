// Package network knows how this computer reaches the internet.
package network

import (
	"errors"
	"net"
	"net/http"
	"net/url"
	"path"
	"strings"
)

// Where a proxy comes from.
const (
	System = "system"
	None   = "none"
	Own    = "own"
)

// Proxy is a server that all connections go through.
type Proxy struct {
	Mode string
	// Address, User and Password are only for Own.
	Address, User, Password string
}

// Check returns an error in words for a person when the address cannot be used.
func (p Proxy) Check() error {
	if p.Mode != Own || strings.TrimSpace(p.Address) == "" {
		return nil
	}
	_, err := p.link()
	return err
}

func (p Proxy) link() (*url.URL, error) {
	address := strings.TrimSpace(p.Address)
	if !strings.Contains(address, "://") {
		address = "http://" + address
	}
	parsed, err := url.Parse(address)
	if err != nil || parsed.Hostname() == "" {
		return nil, errors.New("A proxy address looks like proxy.example.com:8080.")
	}
	switch parsed.Scheme {
	case "http", "https", "socks5", "socks5h":
	case "socks":
		parsed.Scheme = "socks5"
	default:
		return nil, errors.New("A proxy address starts with http://, https:// or socks5://.")
	}
	link := &url.URL{Scheme: parsed.Scheme, Host: parsed.Host, User: parsed.User}
	if p.User != "" {
		link.User = url.UserPassword(p.User, p.Password)
	}
	return link, nil
}

// For returns the proxy for a request, or nil. It fits into http.Transport.
func (p Proxy) For(request *http.Request) (*url.URL, error) {
	switch p.Mode {
	case None:
		return nil, nil
	case Own:
		if strings.TrimSpace(p.Address) == "" || IsLocal(request.URL.Hostname()) {
			return nil, nil
		}
		return p.link()
	}
	if link, err := http.ProxyFromEnvironment(request); err != nil || link != nil {
		return link, err
	}
	if IsLocal(request.URL.Hostname()) {
		return nil, nil
	}
	return ofSystem(request.URL), nil
}

// Environment tells other programs about the proxy. A password would be visible
// to everybody among the arguments of a program, and here it is not.
func (p Proxy) Environment() []string {
	switch p.Mode {
	case None:
		return []string{"NO_PROXY=*", "no_proxy=*"}
	case Own:
		link, err := p.link()
		if err != nil || strings.TrimSpace(p.Address) == "" {
			return nil
		}
		address := link.String()
		return []string{"HTTP_PROXY=" + address, "HTTPS_PROXY=" + address, "ALL_PROXY=" + address}
	}
	return nil
}

// IsLocal is true for this computer and for what is in the same building. These
// are reached without the internet.
func IsLocal(host string) bool {
	if ip := net.ParseIP(host); ip != nil {
		return ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast()
	}
	host = strings.ToLower(strings.TrimSuffix(host, "."))
	return !strings.Contains(host, ".") || strings.HasSuffix(host, ".local") || strings.HasSuffix(host, ".localhost")
}

// choose reads what Windows writes, such as "proxy:8080" or "http=a:80;https=b:443;socks=c:1080".
func choose(list, scheme string) *url.URL {
	entries := strings.FieldsFunc(list, func(r rune) bool { return r == ';' || r == ' ' })
	for _, wanted := range []string{scheme, "", "socks"} {
		for _, entry := range entries {
			kind, address, named := strings.Cut(entry, "=")
			if !named {
				kind, address = "", entry
			}
			if !strings.EqualFold(kind, wanted) || address == "" {
				continue
			}
			if !strings.Contains(address, "://") {
				address = "http://" + address
				if wanted == "socks" {
					address = "socks5" + strings.TrimPrefix(address, "http")
				}
			}
			if link, err := url.Parse(address); err == nil && link.Host != "" {
				return link
			}
		}
	}
	return nil
}

// bypassed tells whether a host is on the list of those that need no proxy.
func bypassed(host, list string) bool {
	host = strings.ToLower(host)
	for _, entry := range strings.FieldsFunc(strings.ToLower(list), func(r rune) bool { return r == ';' || r == ' ' || r == ',' }) {
		if _, after, found := strings.Cut(entry, "://"); found {
			entry = after
		}
		if entry == "<local>" {
			if !strings.Contains(host, ".") {
				return true
			}
			continue
		}
		if same, err := path.Match(entry, host); err == nil && same {
			return true
		}
	}
	return false
}

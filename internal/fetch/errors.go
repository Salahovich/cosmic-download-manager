package fetch

import (
	"crypto/tls"
	"errors"
	"net"
	"net/http"
	"strconv"
	"time"

	"github.com/Salahovich/cosmic-download-manager/internal/model"
)

// WriteError is a problem with the disk, not with the internet.
type WriteError struct{ Err error }

func (e *WriteError) Error() string { return "could not write the file: " + e.Err.Error() }

func (e *WriteError) Unwrap() error { return e.Err }

var (
	ErrInsecure = errors.New("a protected link leads to an unprotected one")
	ErrStalled  = errors.New("the server stopped sending")
	// ErrChanging means that the file on the server is not the one we started with.
	ErrChanging = errors.New("the file on the server has changed")
)

// StatusError is an answer that is not a file.
type StatusError struct {
	Code int
	// RetryAfter is how long the server asks to wait, or 0.
	RetryAfter time.Duration
}

func (e *StatusError) Error() string { return "the server answered " + strconv.Itoa(e.Code) }

func (e *StatusError) busy() bool {
	return e.Code == http.StatusTooManyRequests || e.Code == http.StatusServiceUnavailable
}

// lasting tells that asking again gives the same answer.
func (e *StatusError) lasting() bool {
	return e.Code < 500 && e.Code != http.StatusTooManyRequests && e.Code != http.StatusRequestTimeout
}

// ProxyError is an answer from the proxy instead of the server.
type ProxyError struct{ Code int }

func (e *ProxyError) Error() string { return "the proxy answered " + strconv.Itoa(e.Code) }

// ErrUnreachable is for other packages that could not reach a server.
var ErrUnreachable = errors.New("the server could not be reached")

// Unreachable tells whether an error can come from a missing connection to the
// internet, and not from the server, the disk or the person.
func Unreachable(err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, ErrUnreachable) {
		return true
	}
	var status *StatusError
	var proxy *ProxyError
	var write *WriteError
	var certificate *tls.CertificateVerificationError
	var failure *model.Failure
	return !errors.As(err, &status) && !errors.As(err, &proxy) && !errors.As(err, &write) && !errors.As(err, &certificate) &&
		!errors.As(err, &failure) && !errors.Is(err, ErrInsecure) && !errors.Is(err, ErrChanging)
}

// IsAnswer tells whether an error is about the server or the way to it.
func IsAnswer(err error) bool {
	var status *StatusError
	var proxy *ProxyError
	var network net.Error
	return errors.As(err, &status) || errors.As(err, &proxy) || errors.As(err, &network) || errors.Is(err, ErrChanging) || errors.Is(err, ErrStalled)
}

func statusError(resp *http.Response) error {
	e := &StatusError{Code: resp.StatusCode}
	after := resp.Header.Get("Retry-After")
	if seconds, err := strconv.Atoi(after); err == nil {
		e.RetryAfter = time.Duration(max(0, seconds)) * time.Second
	} else if when, err := http.ParseTime(after); err == nil {
		e.RetryAfter = max(0, time.Until(when))
	}
	return e
}

package repositories

import (
	"net"
	"net/http"
	"time"
)

// The timeouts every call to GitHub and SonarQube Cloud runs under. A client
// with none waits forever on a connection that stalls: two `harden-repos` dry
// runs hung that way, and a scheduled job would hang until its job timeout
// instead of failing the one call.
const (
	// HTTPRequestTimeout bounds one request end to end, reading the body
	// included. A GraphQL search page or a REST listing page answers in a few
	// seconds, and GitHub itself stops a GraphQL query after ten.
	HTTPRequestTimeout = 60 * time.Second
	// httpDialTimeout bounds opening the TCP connection.
	httpDialTimeout = 10 * time.Second
	// httpKeepAlive is the TCP keep-alive period, the default dialer's.
	httpKeepAlive = 30 * time.Second
	// httpTLSHandshakeTimeout bounds the TLS handshake, the default
	// transport's value.
	httpTLSHandshakeTimeout = 10 * time.Second
	// httpResponseHeaderTimeout bounds the wait for the response headers once
	// the request is written. It leaves room under HTTPRequestTimeout for a
	// SonarQube Cloud bulk change, the slowest call made here.
	httpResponseHeaderTimeout = 45 * time.Second
)

// NewHTTPClient returns the client every call to GitHub and SonarQube Cloud
// goes through: NewGithubClientWithToken starts every go-github client from
// it, and the SonarQube Cloud adapter uses it directly. Its transport is a
// clone of [http.DefaultTransport], so the environment's proxy settings still
// apply, with dial, TLS-handshake and response-header timeouts, and each
// request has HTTPRequestTimeout overall. It never retries: a stalled call
// fails with a timeout error, which the caller reports through its own error
// path.
func NewHTTPClient() *http.Client {
	return NewHTTPClientWithTimeout(HTTPRequestTimeout)
}

// NewHTTPClientWithTimeout is NewHTTPClient with another overall timeout per
// request. The tests use it to prove that a stalled call fails without
// waiting a minute.
func NewHTTPClientWithTimeout(timeout time.Duration) *http.Client {
	return &http.Client{Transport: newHTTPTransport(), Timeout: timeout}
}

// newHTTPTransport clones [http.DefaultTransport], which keeps its proxy
// settings, connection pool and HTTP/2, and bounds the dial, the TLS
// handshake and the wait for the response headers.
func newHTTPTransport() *http.Transport {
	transport := &http.Transport{Proxy: http.ProxyFromEnvironment, ForceAttemptHTTP2: true}
	if base, ok := http.DefaultTransport.(*http.Transport); ok {
		transport = base.Clone()
	}
	transport.DialContext = (&net.Dialer{Timeout: httpDialTimeout, KeepAlive: httpKeepAlive}).DialContext
	transport.TLSHandshakeTimeout = httpTLSHandshakeTimeout
	transport.ResponseHeaderTimeout = httpResponseHeaderTimeout
	return transport
}

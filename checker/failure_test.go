package checker

import (
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
	"time"
)

// listen serves every accepted connection with handle until the test ends.
func listen(t *testing.T, handle func(net.Conn)) string {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { l.Close() })
	go func() {
		for {
			c, err := l.Accept()
			if err != nil {
				return
			}
			go handle(c)
		}
	}()
	return l.Addr().String()
}

func closedAddr(t *testing.T) string {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	return l.Addr().String()
}

// The reasons are derived from errors net/http really returns, not from made-up ones.
func TestFailureReason(t *testing.T) {
	untrusted := httptest.NewTLSServer(http.NotFoundHandler())
	defer untrusted.Close()

	eof := listen(t, func(c net.Conn) { c.Read(make([]byte, 4096)); c.Close() })
	reset := listen(t, func(c net.Conn) {
		io.ReadAtLeast(c, make([]byte, 1), 1)
		c.(*net.TCPConn).SetLinger(0)
		c.Close()
	})
	silent := listen(t, func(c net.Conn) { io.Copy(io.Discard, c) })

	cases := []struct {
		name, url, proxy, want string
	}{
		{"timeout", "http://" + silent, "", failureTimeout},
		{"closed", "http://" + eof, "", failureClosed},
		{"reset", "http://" + reset, "", failureReset},
		{"refused", "http://" + closedAddr(t), "", failureRefused},
		{"untrusted certificate", untrusted.URL, "", failureTLS},
		{"not a tls server", "https://" + listen(t, func(c net.Conn) { c.Write([]byte("hello\n")); io.Copy(io.Discard, c) }), "", failureTLS},
		{"socks inbound down", "http://example.com", "socks5://" + closedAddr(t), failureProxy},
		{"socks inbound closes", "http://example.com", "socks5://" + eof, failureProxy},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			tr := &http.Transport{DisableKeepAlives: true}
			if tc.proxy != "" {
				u, _ := url.Parse(tc.proxy)
				tr.Proxy = http.ProxyURL(u)
			}
			client := &http.Client{Transport: tr, Timeout: 500 * time.Millisecond}
			_, err := client.Get(tc.url)
			if err == nil {
				t.Fatal("expected an error")
			}
			if got := failureReason(err); got != tc.want {
				t.Errorf("%v: got %q, want %q", err, got, tc.want)
			}
		})
	}

	if got := failureReason(&net.DNSError{Err: "no such host", IsNotFound: true}); got != failureDNS {
		t.Errorf("dns: got %q", got)
	}
}

func TestCheckByIPReturnsExitIP(t *testing.T) {
	for body, want := range map[string]string{
		"203.0.113.7\n":     "203.0.113.7",
		" 2001:DB8::1 ":     "2001:db8::1",
		"<html>oops</html>": "",
	} {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			io.WriteString(w, body)
		}))
		pc := &ProxyChecker{ipCheck: srv.URL, currentIP: "198.51.100.1"}
		ok, _, exitIP, _, err := pc.checkByIP(srv.Client())
		srv.Close()
		if err != nil || !ok || exitIP != want {
			t.Errorf("body %q: ok=%v err=%v exitIP=%q, want %q", body, ok, err, exitIP, want)
		}
	}
}

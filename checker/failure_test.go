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

// socksServer accepts every SOCKS5 request before connecting anywhere, as Xray does,
// and hands the connection to handle.
func socksServer(t *testing.T, handle func(net.Conn)) string {
	return listen(t, func(c net.Conn) {
		buf := make([]byte, 512)
		c.Read(buf)
		c.Write([]byte{5, 0})
		c.Read(buf)
		c.Write([]byte{5, 0, 0, 1, 0, 0, 0, 0, 0, 0})
		handle(c)
	})
}

// Errors come from real requests through a SOCKS server, the way checks are made.
func TestFailureReason(t *testing.T) {
	untrusted := httptest.NewTLSServer(http.NotFoundHandler())
	defer untrusted.Close()
	plain := httptest.NewServer(http.NotFoundHandler())
	defer plain.Close()

	readRequest := func(c net.Conn) { c.Read(make([]byte, 4096)) }
	forward := func(addr string) func(net.Conn) {
		return func(c net.Conn) {
			up, err := net.Dial("tcp", addr)
			if err != nil {
				c.Close()
				return
			}
			go io.Copy(up, c)
			io.Copy(c, up)
			c.Close()
		}
	}

	cases := []struct {
		name, url, proxy, want string
	}{
		{"silent", "http://example.com", socksServer(t, func(c net.Conn) { io.Copy(io.Discard, c) }), failureTimeout},
		{"closed", "http://example.com", socksServer(t, func(c net.Conn) { readRequest(c); c.Close() }), failureClosed},
		{"reset", "http://example.com", socksServer(t, func(c net.Conn) {
			readRequest(c)
			c.(*net.TCPConn).SetLinger(0)
			c.Close()
		}), failureClosed},
		{"closed during tls handshake", "https://example.com", socksServer(t, func(c net.Conn) { readRequest(c); c.Close() }), failureClosed},
		{"untrusted certificate", "https://example.com", socksServer(t, forward(untrusted.Listener.Addr().String())), failureTLS},
		{"plain http on https url", "https://example.com", socksServer(t, forward(plain.Listener.Addr().String())), failureTLS},
		{"inbound down", "http://example.com", closedAddr(t), failureProxy},
		{"inbound closes handshake", "http://example.com", listen(t, func(c net.Conn) { readRequest(c); c.Close() }), failureProxy},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			client := &http.Client{
				Transport: &http.Transport{
					Proxy:             http.ProxyURL(&url.URL{Scheme: "socks5", Host: tc.proxy}),
					DisableKeepAlives: true,
				},
				Timeout: 500 * time.Millisecond,
			}
			_, err := client.Get(tc.url)
			if err == nil {
				t.Fatal("expected an error")
			}
			if got := failureReason(err); got != tc.want {
				t.Errorf("%v: got %q, want %q", err, got, tc.want)
			}
		})
	}
}

// A download that breaks midway must report the cause, not an invalid response.
func TestCheckByDownloadInterrupted(t *testing.T) {
	for want, end := range map[string]func(net.Conn){
		failureTimeout: func(c net.Conn) { io.Copy(io.Discard, c) },
		failureClosed:  func(c net.Conn) { c.Close() },
	} {
		addr := listen(t, func(c net.Conn) {
			c.Read(make([]byte, 4096))
			io.WriteString(c, "HTTP/1.1 200 OK\r\nContent-Length: 100000\r\n\r\npartial")
			end(c)
		})
		pc := &ProxyChecker{downloadURL: "http://" + addr, downloadTimeout: 1, downloadMinSize: 50000}
		ok, _, _, err := pc.checkByDownload(&http.Client{Transport: &http.Transport{DisableKeepAlives: true}})
		if ok || err == nil {
			t.Fatalf("%s: ok=%v err=%v, want an error", want, ok, err)
		}
		if got := failureReason(err); got != want {
			t.Errorf("%v: got %q, want %q", err, got, want)
		}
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

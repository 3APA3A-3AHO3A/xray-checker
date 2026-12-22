package checker

import (
	"crypto/tls"
	"errors"
	"io"
	"net"
	"syscall"
)

// Values of the "reason" label of xray_proxy_failure. The set is fixed, so the label
// stays low-cardinality; the full error text is in the log.
const (
	failureTimeout         = "timeout"
	failureProxy           = "proxy"            // the local Xray SOCKS inbound refused the request
	failureDNS             = "dns"              // host name did not resolve
	failureTLS             = "tls"              // TLS handshake or certificate error
	failureRefused         = "refused"          // connection refused
	failureReset           = "reset"            // connection reset
	failureClosed          = "closed"           // connection closed without an answer (EOF)
	failureInvalidResponse = "invalid_response" // wrong status, unchanged IP or too few bytes
	failureOther           = "other"
)

// failureReason maps the error of a request made through a proxy to a reason above.
func failureReason(err error) string {
	var netErr net.Error
	if errors.As(err, &netErr) && netErr.Timeout() {
		return failureTimeout
	}

	// net/http reports a failed dial or SOCKS handshake with the proxy itself this way.
	var opErr *net.OpError
	if errors.As(err, &opErr) && (opErr.Op == "proxyconnect" || opErr.Op == "socks connect") {
		return failureProxy
	}

	var dnsErr *net.DNSError
	var certErr *tls.CertificateVerificationError
	var recordErr tls.RecordHeaderError
	var alertErr tls.AlertError
	switch {
	case errors.As(err, &dnsErr):
		return failureDNS
	case errors.As(err, &certErr), errors.As(err, &recordErr), errors.As(err, &alertErr),
		errors.As(err, &opErr) && opErr.Op == "remote error":
		return failureTLS
	case errors.Is(err, syscall.ECONNREFUSED):
		return failureRefused
	case errors.Is(err, syscall.ECONNRESET), errors.Is(err, syscall.EPIPE):
		return failureReset
	case errors.Is(err, io.EOF), errors.Is(err, io.ErrUnexpectedEOF):
		return failureClosed
	}
	return failureOther
}

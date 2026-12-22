package checker

import (
	"crypto/tls"
	"errors"
	"io"
	"net"
	"net/http"
	"syscall"
)

// Values of the "reason" label of xray_proxy_failure. The set is fixed, so the label
// stays low-cardinality; the full error text is in the log.
//
// Checks go through the local Xray SOCKS inbound, which accepts the request before it
// dials the proxy server. Whatever goes wrong behind it (server refuses, resets, does
// not resolve, fails the TLS handshake) normally reaches the checker as a closed
// connection, or as a timeout if that comes first, so these cases share one reason.
const (
	failureTimeout         = "timeout"          // no answer in time
	failureClosed          = "closed"           // Xray closed the connection without an answer
	failureTLS             = "tls"              // TLS error of the check URL, seen through the proxy
	failureInvalidResponse = "invalid_response" // wrong status, unchanged IP or too few bytes
	failureProxy           = "proxy"            // the local Xray inbound is not available
	failureOther           = "other"
)

// failureReason maps the error of a request made through a proxy to a reason above.
func failureReason(err error) string {
	var netErr net.Error
	if errors.As(err, &netErr) && netErr.Timeout() {
		return failureTimeout
	}

	// net/http reports a failed dial of the SOCKS inbound or its handshake this way.
	var opErr *net.OpError
	if errors.As(err, &opErr) && (opErr.Op == "proxyconnect" || opErr.Op == "socks connect") {
		return failureProxy
	}

	var certErr *tls.CertificateVerificationError
	var recordErr tls.RecordHeaderError
	switch {
	case errors.As(err, &certErr), errors.As(err, &recordErr), errors.Is(err, http.ErrSchemeMismatch),
		errors.As(err, &opErr) && opErr.Op == "remote error": // TLS alert
		return failureTLS
	case errors.Is(err, io.EOF), errors.Is(err, io.ErrUnexpectedEOF),
		errors.Is(err, syscall.ECONNRESET), errors.Is(err, syscall.EPIPE):
		return failureClosed
	}
	return failureOther
}

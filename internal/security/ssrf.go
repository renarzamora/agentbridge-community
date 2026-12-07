package security

import (
	"fmt"
	"net"
	"net/url"
	"strings"
)

// IsBlockedSSRFHost blocks cloud metadata endpoints (169.254.0.0/16, fd00:ec2::254),
// link-local addresses, and unspecified addresses.
func IsBlockedSSRFHost(host string) bool {
	clean := strings.TrimSpace(strings.ToLower(host))
	if clean == "" {
		return true
	}
	if clean == "metadata.google.internal" ||
		clean == "metadata.goog" ||
		clean == "169.254.169.254" ||
		strings.HasPrefix(clean, "169.254.") ||
		strings.HasPrefix(clean, "fd00:ec2::") {
		return true
	}
	if ip := net.ParseIP(clean); ip != nil {
		if ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() || ip.IsUnspecified() {
			return true
		}
	}
	return false
}

// ValidateHTTPURL parses and validates an HTTP(S) URL against SSRF metadata barriers.
func ValidateHTTPURL(rawURL string) (*url.URL, error) {
	if strings.TrimSpace(rawURL) == "" {
		return nil, fmt.Errorf("CRITICAL: URL is mandatory")
	}

	target, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil {
		return nil, fmt.Errorf("CRITICAL: Malformed URL provided: %w", err)
	}

	if target.Host == "" || (target.Scheme != "http" && target.Scheme != "https") {
		return nil, fmt.Errorf("CRITICAL: URL must be an absolute http(s) URL")
	}

	if IsBlockedSSRFHost(target.Hostname()) {
		return nil, fmt.Errorf("CRITICAL: SSRF Block. Target host %q is in a forbidden metadata or link-local range", target.Hostname())
	}

	return target, nil
}

package windows

import (
	"encoding/base32"
	"net/url"
	"strings"
)

const webSchemeTLD = ".viva-app.invalid"

// webSchemeHost puts the custom authority in the HTTPS host, leaving the path untouched.
// Base32 keeps ports, IPv6 and other authorities out of DNS syntax; label boundaries carry
// no data, so even a long authority remains reversible. "0" names an empty authority.
func webSchemeHost(scheme, authority string) string {
	encoded := strings.ToLower(base32.StdEncoding.WithPadding(base32.NoPadding).EncodeToString([]byte(strings.ToLower(authority))))
	if encoded == "" {
		encoded = "0"
	}
	var host strings.Builder
	for len(encoded) > 63 {
		host.WriteString(encoded[:63])
		host.WriteByte('.')
		encoded = encoded[63:]
	}
	host.WriteString(encoded)
	host.WriteByte('.')
	host.WriteString(scheme)
	host.WriteString(webSchemeTLD)
	return host.String()
}

// WebSchemeURL is the address under which a page has one of its custom scheme. It translates only this page's custom scheme. A host per authority keeps
// both root-relative resources and the browser's same-origin checks meaningful.
func WebSchemeURL(scheme, address string) string {
	parsed, err := url.Parse(address)
	if err != nil || parsed.Opaque != "" || !strings.EqualFold(parsed.Scheme, scheme) || scheme == "" {
		return address
	}
	parsed.Scheme, parsed.Host = "https", webSchemeHost(scheme, parsed.Host)
	return parsed.String()
}

// appWebSchemeAddress reverses the mapping for policy and load callbacks. Foreign HTTPS
// addresses, including lookalikes and non-canonical encodings, remain foreign addresses.
func appWebSchemeAddress(scheme, address string) string {
	parsed, err := url.Parse(address)
	if err != nil || parsed.Scheme != "https" || scheme == "" {
		return address
	}
	encoded, ok := strings.CutSuffix(parsed.Host, "."+scheme+webSchemeTLD)
	if !ok {
		return address
	}
	authority := ""
	if encoded != "0" {
		decoded, err := base32.StdEncoding.WithPadding(base32.NoPadding).DecodeString(strings.ToUpper(strings.ReplaceAll(encoded, ".", "")))
		if err != nil {
			return address
		}
		authority = string(decoded)
	}
	if webSchemeHost(scheme, authority) != parsed.Host {
		return address
	}
	parsed.Scheme, parsed.Host = scheme, authority
	return parsed.String()
}

// webSchemeResourcePath is the decoded path Serve receives. The authority lives in the host,
// so no path segment is discarded; the same rule serves synchronous and deferred requests.
func webSchemeResourcePath(scheme, address string) (string, bool) {
	parsed, err := url.Parse(appWebSchemeAddress(scheme, address))
	if err != nil || parsed.Scheme != scheme || parsed.Opaque != "" || scheme == "" {
		return "", false
	}
	return strings.TrimPrefix(parsed.Path, "/"), true
}

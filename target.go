package main

import (
	"fmt"
	"net"
	"net/netip"
	"regexp"
	"strconv"
	"strings"
)

var loopbackURL = regexp.MustCompile(`(?i)^(https?)://(localhost|127(?:\.[0-9]{1,3}){3}|\[::1\])(?::([0-9]+))?(?:[/?#].*)?$`)
var sshTarget = regexp.MustCompile(`^(?:([A-Za-z0-9_][A-Za-z0-9_.-]*)@)?(\[[0-9A-Fa-f:]+\]|[A-Za-z0-9][A-Za-z0-9._-]*)(?::([0-9]+))?$`)

func endpoint(raw string) (string, string, bool) {
	if strings.ContainsFunc(raw, func(r rune) bool { return r <= 32 || r == 127 || r == '\\' }) {
		return "", "", false
	}
	parts := loopbackURL.FindStringSubmatch(raw)
	if parts == nil {
		return "", "", false
	}
	host := strings.Trim(strings.ToLower(parts[2]), "[]")
	if host != "localhost" {
		addr, err := netip.ParseAddr(host)
		if err != nil || !addr.IsLoopback() {
			return "", "", false
		}
	}
	port := parts[3]
	if port == "" {
		port = "80"
		if strings.EqualFold(parts[1], "https") {
			port = "443"
		}
	}
	port, ok := validPort(port)
	return host, port, ok
}

func validPort(port string) (string, bool) {
	n, err := strconv.ParseUint(port, 10, 16)
	return strconv.FormatUint(n, 10), err == nil && n != 0
}

func destination(target string) (host string, options []string, err error) {
	user, address, marked := strings.Cut(target, "@")
	if !marked {
		address, user = user, ""
	}
	parts := sshTarget.FindStringSubmatch(target)
	port := ""
	if parts != nil {
		user, host, port = parts[1], strings.Trim(parts[2], "[]"), parts[3]
		if strings.HasPrefix(parts[2], "[") {
			if ip, err := netip.ParseAddr(host); err != nil || !ip.Is6() {
				return "", nil, fmt.Errorf("invalid IPv6 SSH target")
			}
		}
	} else if ip, err := netip.ParseAddr(address); err == nil && ip.Is6() && ip.Zone() == "" && (!marked || sshTarget.MatchString(user+"@host")) {
		host = address
	} else {
		return "", nil, fmt.Errorf("unsupported SSH target registered in Herdr")
	}
	if port != "" {
		var ok bool
		port, ok = validPort(port)
		if !ok {
			return "", nil, fmt.Errorf("invalid SSH port registered in Herdr")
		}
		options = append(options, "-p", port)
	}
	if user != "" {
		options = append(options, "-l", user)
	}
	return host, options, nil
}

func forwardSpecs(host, port string) []string {
	target := net.JoinHostPort(host, port)
	if host == "localhost" {
		return []string{"127.0.0.1:" + port + ":" + target, "[::1]:" + port + ":" + target}
	}
	return []string{target + ":" + target}
}

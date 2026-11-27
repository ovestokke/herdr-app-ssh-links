package main

import (
	"reflect"
	"testing"
)

func TestEndpoint(t *testing.T) {
	for _, tt := range []struct{ url, host, port string }{
		{"HTTP://LOCALHOST/docs?a=1#intro", "localhost", "80"},
		{"https://127.0.0.2/", "127.0.0.2", "443"},
		{"https://[::1]:8443", "::1", "8443"},
		{"http://127.0.0.1:00080", "127.0.0.1", "80"},
	} {
		host, port, ok := endpoint(tt.url)
		if !ok || host != tt.host || port != tt.port {
			t.Errorf("endpoint(%q) = %q, %q, %t", tt.url, host, port, ok)
		}
	}
	for _, url := range []string{
		"ftp://localhost:1234", "http://localhost.evil.test", "http://localhost@evil.test",
		"http://localhost\\@evil.test", "http://local\thost:8000", "http://localhost\n",
		"http://[::]", "http://127.0.0.01", "http://127.0.0.256", "http://localhost:65536",
		"http://localhost:0",
	} {
		if _, _, ok := endpoint(url); ok {
			t.Errorf("accepted %q", url)
		}
	}
}

func TestDestination(t *testing.T) {
	for _, tt := range []struct {
		input, host string
		options     []string
	}{
		{"dev-box", "dev-box", nil},
		{"developer@dev.example.net:2222", "dev.example.net", []string{"-p", "2222", "-l", "developer"}},
		{"developer@[2001:db8::1]:2222", "2001:db8::1", []string{"-p", "2222", "-l", "developer"}},
		{"developer@2001:db8::1", "2001:db8::1", []string{"-l", "developer"}},
	} {
		host, opts, err := destination(tt.input)
		if err != nil || host != tt.host || !reflect.DeepEqual(opts, tt.options) {
			t.Errorf("destination(%q) = %q, %v, %v", tt.input, host, opts, err)
		}
	}
	for _, input := range []string{"-oProxyCommand=hello", "host;cmd", "user name@host", "user@host:0", "user@host:65536", "[999::g]", "user@@host"} {
		if _, _, err := destination(input); err == nil {
			t.Errorf("accepted %q", input)
		}
	}
}

func TestForwardSpecs(t *testing.T) {
	for _, tt := range []struct {
		host  string
		specs []string
	}{
		{"localhost", []string{"127.0.0.1:3000:localhost:3000", "[::1]:3000:localhost:3000"}},
		{"127.0.0.2", []string{"127.0.0.2:3000:127.0.0.2:3000"}},
		{"::1", []string{"[::1]:3000:[::1]:3000"}},
	} {
		if got := forwardSpecs(tt.host, "3000"); !reflect.DeepEqual(got, tt.specs) {
			t.Errorf("forwardSpecs(%q) = %v", tt.host, got)
		}
	}
}

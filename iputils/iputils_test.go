package iputils

import (
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func setDNSLookups(
	t *testing.T,
	ipFn func(string) ([]net.IP, error),
	cnameFn func(string) (string, error),
) {
	t.Helper()
	origIP, origCNAME := lookupIP, lookupCNAME
	lookupIP, lookupCNAME = ipFn, cnameFn
	t.Cleanup(func() {
		lookupIP, lookupCNAME = origIP, origCNAME
	})
}

func setIPObtainServices(t *testing.T, services []string) {
	t.Helper()
	original := ipObtainServices
	ipObtainServices = services
	t.Cleanup(func() {
		ipObtainServices = original
	})
}

func TestGetPublicIP(t *testing.T) {
	correctServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = fmt.Fprint(w, "127.0.0.1\r\n")
	}))
	defer correctServer.Close()

	failedServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer failedServer.Close()

	emptyServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = fmt.Fprint(w, "\r\n")
	}))
	defer emptyServer.Close()

	t.Run("First server answers correctly and trims CRLF", func(t *testing.T) {
		setIPObtainServices(t, []string{correctServer.URL, failedServer.URL})

		ip, err := GetPublicIp()
		require.NoError(t, err)
		assert.Equal(t, "127.0.0.1", ip)
	})

	t.Run("Falls back when first server fails", func(t *testing.T) {
		setIPObtainServices(t, []string{failedServer.URL, correctServer.URL})

		ip, err := GetPublicIp()
		require.NoError(t, err)
		assert.Equal(t, "127.0.0.1", ip)
	})

	t.Run("Falls back when first server returns empty body", func(t *testing.T) {
		setIPObtainServices(t, []string{emptyServer.URL, correctServer.URL})

		ip, err := GetPublicIp()
		require.NoError(t, err)
		assert.Equal(t, "127.0.0.1", ip)
	})

	t.Run("Falls back when first URL is invalid", func(t *testing.T) {
		setIPObtainServices(t, []string{"://invalid-url", correctServer.URL})

		ip, err := GetPublicIp()
		require.NoError(t, err)
		assert.Equal(t, "127.0.0.1", ip)
	})

	t.Run("Falls back when first server is unreachable", func(t *testing.T) {
		closedServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
		closedURL := closedServer.URL
		closedServer.Close()

		setIPObtainServices(t, []string{closedURL, correctServer.URL})

		ip, err := GetPublicIp()
		require.NoError(t, err)
		assert.Equal(t, "127.0.0.1", ip)
	})

	t.Run("Falls back when reading response body fails", func(t *testing.T) {
		truncatedServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Length", "100")
			w.WriteHeader(http.StatusOK)
			if hijacker, ok := w.(http.Hijacker); ok {
				if conn, _, err := hijacker.Hijack(); err == nil {
					_ = conn.Close()
				}
			}
		}))
		defer truncatedServer.Close()

		setIPObtainServices(t, []string{truncatedServer.URL, correctServer.URL})

		ip, err := GetPublicIp()
		require.NoError(t, err)
		assert.Equal(t, "127.0.0.1", ip)
	})

	t.Run("Returns error when no server can answer correctly", func(t *testing.T) {
		setIPObtainServices(t, []string{failedServer.URL})

		ip, err := GetPublicIp()
		assert.Error(t, err)
		assert.Equal(t, "", ip)
	})
}

func TestFqdnToIP(t *testing.T) {
	t.Run("Returns IPv4 literal directly", func(t *testing.T) {
		ip, err := FqdnToIP("192.0.2.1")
		require.NoError(t, err)
		assert.Equal(t, "192.0.2.1", ip)
	})

	t.Run("Returns IPv6 literal directly", func(t *testing.T) {
		ip, err := FqdnToIP("2001:db8::1")
		require.NoError(t, err)
		assert.Equal(t, "2001:db8::1", ip)
	})

	t.Run("Resolves via CNAME when domain has no IPv4 records", func(t *testing.T) {
		setDNSLookups(
			t,
			func(host string) ([]net.IP, error) {
				if host == "alias.example.com" {
					return []net.IP{net.ParseIP("2001:db8::1")}, nil
				}
				return []net.IP{net.ParseIP("192.0.2.55")}, nil
			},
			func(host string) (string, error) {
				assert.Equal(t, "alias.example.com", host)
				return "target.example.com", nil
			},
		)

		ip, err := FqdnToIP("alias.example.com")
		require.NoError(t, err)
		assert.Equal(t, "192.0.2.55", ip)
	})

	t.Run("Returns error when CNAME lookup fails", func(t *testing.T) {
		setDNSLookups(
			t,
			func(string) ([]net.IP, error) {
				return []net.IP{net.ParseIP("2001:db8::1")}, nil
			},
			func(string) (string, error) {
				return "", errors.New("cname lookup failed")
			},
		)

		ip, err := FqdnToIP("alias.example.com")
		assert.Error(t, err)
		assert.Equal(t, "", ip)
	})

	t.Run("Can solve example.com", func(t *testing.T) {
		if testing.Short() {
			t.Skip("skipping live DNS lookup in short mode")
		}

		ip, err := FqdnToIP("example.com")
		require.NoError(t, err)

		parsedIP := net.ParseIP(ip)
		require.NotNil(t, parsedIP)
		assert.NotNil(t, parsedIP.To4())
	})

	t.Run("Cannot resolve a nonexistent domain", func(t *testing.T) {
		if testing.Short() {
			t.Skip("skipping live DNS lookup in short mode")
		}

		ip, err := FqdnToIP("invented.domain.notld")
		assert.Error(t, err)
		assert.Equal(t, "", ip)
	})
}

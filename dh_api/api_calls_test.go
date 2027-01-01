package dh_api

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type failingBodyReader struct{}

func (failingBodyReader) Read([]byte) (int, error) { return 0, errors.New("read failed") }
func (failingBodyReader) Close() error             { return nil }

type failingBodyRoundTripper struct{}

func (failingBodyRoundTripper) RoundTrip(*http.Request) (*http.Response, error) {
	return &http.Response{
		StatusCode: http.StatusOK,
		Body:       failingBodyReader{},
		Header:     make(http.Header),
	}, nil
}

func newTestServer(t *testing.T, body string, gotQuery *url.Values) *DinahostingClient {
	t.Helper()

	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if gotQuery != nil {
			*gotQuery = r.URL.Query()
		}
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(ts.Close)

	return &DinahostingClient{
		httpClient:   ts.Client(),
		baseURL:      ts.URL,
		username:     "testuser",
		password:     "testpassword",
		responseType: "json",
	}
}

func TestGetTypeIpRecords(t *testing.T) {
	tests := []struct {
		name        string
		recordType  RecordType
		wantCommand string
		wantIP      string
		body        string
	}{
		{
			name:        "Can get type A records",
			recordType:  TypeA,
			wantCommand: "Domain_Zone_GetTypeA",
			wantIP:      "192.0.2.1",
			body:        `{"trId":"","responseCode":1000,"errors":[],"data":[{"ip":"192.0.2.1","hostname":"example"}],"command":""}`,
		},
		{
			name:        "Can get type AAAA records",
			recordType:  TypeAAAA,
			wantCommand: "Domain_Zone_GetTypeAAAA",
			wantIP:      "2001:db8::1",
			body:        `{"trId":"","responseCode":1000,"errors":[],"data":[{"ip":"2001:db8::1","hostname":"example"}],"command":""}`,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			var gotQuery url.Values
			client := newTestServer(t, tc.body, &gotQuery)

			response, err := client.GetTypeIpRecords("example.com", tc.recordType)
			require.NoError(t, err)

			assert.Equal(t, tc.wantCommand, gotQuery.Get("command"))
			assert.Equal(t, "example.com", gotQuery.Get("domain"))
			assert.Equal(t, 1000, response.ResponseCode)
			require.Len(t, response.Data, 1)
			assert.Equal(t, "example", response.Data[0].Hostname)
			assert.Equal(t, tc.wantIP, response.Data[0].Ip)
		})
	}

	t.Run("Fails with invalid record type", func(t *testing.T) {
		client := newTestServer(t, `{}`, nil)
		_, err := client.GetTypeIpRecords("example.com", "CNAME")
		assert.Error(t, err)
	})

	t.Run("Returns API error when responseCode is not 1000", func(t *testing.T) {
		client := newTestServer(t, `{"responseCode":2000,"errors":[{"message":"domain not found"}],"data":[]}`, nil)
		_, err := client.GetTypeIpRecords("example.com", TypeA)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "2000")
		assert.Contains(t, err.Error(), "domain not found")
	})

	t.Run("Returns error on invalid JSON response", func(t *testing.T) {
		client := newTestServer(t, `not-json`, nil)
		_, err := client.GetTypeIpRecords("example.com", TypeA)
		assert.Error(t, err)
	})

	t.Run("Returns error when request fails", func(t *testing.T) {
		client := &DinahostingClient{
			httpClient: http.DefaultClient,
			baseURL:    "://invalid-url",
		}
		_, err := client.GetTypeIpRecords("example.com", TypeA)
		assert.Error(t, err)
	})

	t.Run("Returns error when reading response body fails", func(t *testing.T) {
		client := &DinahostingClient{
			httpClient: &http.Client{Transport: failingBodyRoundTripper{}},
			baseURL:    "https://example.com/api",
		}
		_, err := client.GetTypeIpRecords("example.com", TypeA)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "read failed")
	})
}

func TestSetTypeIpRecord(t *testing.T) {
	successBody := `{"trId":"","responseCode":1000,"errors":[],"data":null,"command":""}`

	tests := []struct {
		name        string
		ip          string
		oldIP       string
		recordType  RecordType
		wantCommand string
	}{
		{
			name:        "Can add type A record",
			ip:          "192.0.2.1",
			oldIP:       "",
			recordType:  TypeA,
			wantCommand: "Domain_Zone_AddTypeA",
		},
		{
			name:        "Can update type A record",
			ip:          "192.0.2.1",
			oldIP:       "192.0.2.2",
			recordType:  TypeA,
			wantCommand: "Domain_Zone_UpdateTypeA",
		},
		{
			name:        "Can add type AAAA record",
			ip:          "2001:db8::1",
			oldIP:       "",
			recordType:  TypeAAAA,
			wantCommand: "Domain_Zone_AddTypeAAAA",
		},
		{
			name:        "Can update type AAAA record",
			ip:          "2001:db8::1",
			oldIP:       "2001:db8::2",
			recordType:  TypeAAAA,
			wantCommand: "Domain_Zone_UpdateTypeAAAA",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			var gotQuery url.Values
			client := newTestServer(t, successBody, &gotQuery)

			err := client.SetTypeIpRecord("example.com", "example", tc.ip, tc.oldIP, tc.recordType)
			require.NoError(t, err)

			assert.Equal(t, tc.wantCommand, gotQuery.Get("command"))
			assert.Equal(t, "example.com", gotQuery.Get("domain"))
			assert.Equal(t, "example", gotQuery.Get("hostname"))
			assert.Equal(t, tc.ip, gotQuery.Get("ip"))
		})
	}

	t.Run("Fails with invalid record type on add", func(t *testing.T) {
		client := newTestServer(t, successBody, nil)
		err := client.SetTypeIpRecord("example.com", "example", "192.0.2.1", "", "CNAME")
		assert.Error(t, err)
	})

	t.Run("Fails with invalid record type on update", func(t *testing.T) {
		client := newTestServer(t, successBody, nil)
		err := client.SetTypeIpRecord("example.com", "example", "192.0.2.1", "192.0.2.2", "CNAME")
		assert.Error(t, err)
	})

	t.Run("Returns API error when responseCode is not 1000", func(t *testing.T) {
		client := newTestServer(t, `{"responseCode":2001,"errors":[{"message":"invalid record"}]}`, nil)
		err := client.SetTypeIpRecord("example.com", "example", "192.0.2.1", "", TypeA)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "2001")
		assert.Contains(t, err.Error(), "invalid record")
	})

	t.Run("Returns error on invalid JSON response", func(t *testing.T) {
		client := newTestServer(t, `not-json`, nil)
		err := client.SetTypeIpRecord("example.com", "example", "192.0.2.1", "", TypeA)
		assert.Error(t, err)
	})

	t.Run("Returns error when request fails", func(t *testing.T) {
		client := &DinahostingClient{
			httpClient: http.DefaultClient,
			baseURL:    "://invalid-url",
		}
		err := client.SetTypeIpRecord("example.com", "example", "192.0.2.1", "", TypeA)
		assert.Error(t, err)
	})

	t.Run("Returns error when reading response body fails", func(t *testing.T) {
		client := &DinahostingClient{
			httpClient: &http.Client{Transport: failingBodyRoundTripper{}},
			baseURL:    "https://example.com/api",
		}
		err := client.SetTypeIpRecord("example.com", "example", "192.0.2.1", "", TypeA)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "read failed")
	})
}

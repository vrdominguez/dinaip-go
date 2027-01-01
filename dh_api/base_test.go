package dh_api

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestCreateInstance(t *testing.T) {
	t.Run("Can create an instance with new", func(t *testing.T) {
		client := NewClient("myUser", "myPassword")

		require.NotNil(t, client)
		assert.Equal(t, "myUser", client.username)
		assert.Equal(t, "myPassword", client.password)
		assert.Equal(t, defaultBaseURL, client.baseURL)
		assert.Equal(t, defaultResponseType, client.responseType)
		assert.Equal(t, http.DefaultClient, client.httpClient)
	})
}

func TestDoRequest(t *testing.T) {
	t.Run("Sends POST request with auth and command query params", func(t *testing.T) {
		var gotMethod string
		var gotQuery url.Values

		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			gotMethod = r.Method
			gotQuery = r.URL.Query()
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{"response": "ok"}`))
		}))
		defer server.Close()

		client := &DinahostingClient{
			httpClient:   server.Client(),
			baseURL:      server.URL,
			username:     "testuser",
			password:     "testpass",
			responseType: "json",
		}

		params := url.Values{}
		params.Set("command", "test")
		resp, err := client.DoRequest(params)
		require.NoError(t, err)
		defer resp.Body.Close()

		assert.Equal(t, http.StatusOK, resp.StatusCode)
		assert.Equal(t, http.MethodPost, gotMethod)
		assert.Equal(t, "test", gotQuery.Get("command"))
		assert.Equal(t, "testuser", gotQuery.Get("AUTH_USER"))
		assert.Equal(t, "testpass", gotQuery.Get("AUTH_PWD"))
		assert.Equal(t, "json", gotQuery.Get("responseType"))
	})

	t.Run("Returns error for invalid base URL", func(t *testing.T) {
		client := &DinahostingClient{
			httpClient: http.DefaultClient,
			baseURL:    "://invalid-url",
		}

		resp, err := client.DoRequest(url.Values{})
		assert.Error(t, err)
		assert.Nil(t, resp)
	})
}

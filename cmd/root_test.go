package cmd

import (
	"errors"
	"io"
	"testing"

	log "github.com/sirupsen/logrus"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/vrdominguez/dinaip-go/dh_api"
)

type setRecordCall struct {
	domain     string
	hostname   string
	ip         string
	oldIP      string
	recordType dh_api.RecordType
}

type fakeDNSClient struct {
	getResponses map[string]dh_api.DomainGetZonesResponse
	getErrors    map[string]error
	setError     error
	setCalls     []setRecordCall
}

func (f *fakeDNSClient) GetTypeIpRecords(domain string, rtype dh_api.RecordType) (dh_api.DomainGetZonesResponse, error) {
	if err, ok := f.getErrors[domain]; ok {
		return dh_api.DomainGetZonesResponse{}, err
	}
	return f.getResponses[domain], nil
}

func (f *fakeDNSClient) SetTypeIpRecord(domain, hostname, ip, oldIp string, rtype dh_api.RecordType) error {
	f.setCalls = append(f.setCalls, setRecordCall{
		domain:     domain,
		hostname:   hostname,
		ip:         ip,
		oldIP:      oldIp,
		recordType: rtype,
	})
	return f.setError
}

func TestSyncZones(t *testing.T) {
	t.Run("Creates missing record", func(t *testing.T) {
		restoreLogger(t)
		log.SetOutput(io.Discard)

		client := &fakeDNSClient{
			getResponses: map[string]dh_api.DomainGetZonesResponse{
				"example.com": {ResponseCode: 1000},
			},
		}

		syncZones(client, map[string][]string{"example.com": {"www"}}, "203.0.113.10")

		require.Len(t, client.setCalls, 1)
		assert.Equal(t, setRecordCall{
			domain:     "example.com",
			hostname:   "www",
			ip:         "203.0.113.10",
			oldIP:      "",
			recordType: dh_api.TypeA,
		}, client.setCalls[0])
	})

	t.Run("Handles error when creating missing record", func(t *testing.T) {
		restoreLogger(t)
		log.SetOutput(io.Discard)

		client := &fakeDNSClient{
			getResponses: map[string]dh_api.DomainGetZonesResponse{
				"example.com": {ResponseCode: 1000},
			},
			setError: errors.New("api failure"),
		}

		syncZones(client, map[string][]string{"example.com": {"www"}}, "203.0.113.10")
		assert.Len(t, client.setCalls, 1)
	})

	t.Run("Updates existing record when IP changed", func(t *testing.T) {
		restoreLogger(t)
		log.SetOutput(io.Discard)

		client := &fakeDNSClient{
			getResponses: map[string]dh_api.DomainGetZonesResponse{
				"example.com": {
					ResponseCode: 1000,
					Data: []struct {
						Ip       string `json:"ip"`
						Hostname string `json:"hostname"`
					}{
						{Hostname: "www", Ip: "192.0.2.1"},
					},
				},
			},
		}

		syncZones(client, map[string][]string{"example.com": {"www"}}, "203.0.113.10")

		require.Len(t, client.setCalls, 1)
		assert.Equal(t, setRecordCall{
			domain:     "example.com",
			hostname:   "www",
			ip:         "203.0.113.10",
			oldIP:      "192.0.2.1",
			recordType: dh_api.TypeA,
		}, client.setCalls[0])
	})

	t.Run("Handles error when updating existing record", func(t *testing.T) {
		restoreLogger(t)
		log.SetOutput(io.Discard)

		client := &fakeDNSClient{
			getResponses: map[string]dh_api.DomainGetZonesResponse{
				"example.com": {
					ResponseCode: 1000,
					Data: []struct {
						Ip       string `json:"ip"`
						Hostname string `json:"hostname"`
					}{
						{Hostname: "www", Ip: "192.0.2.1"},
					},
				},
			},
			setError: errors.New("update failed"),
		}

		syncZones(client, map[string][]string{"example.com": {"www"}}, "203.0.113.10")
		assert.Len(t, client.setCalls, 1)
	})

	t.Run("Skips update when IP is unchanged", func(t *testing.T) {
		restoreLogger(t)
		log.SetOutput(io.Discard)

		client := &fakeDNSClient{
			getResponses: map[string]dh_api.DomainGetZonesResponse{
				"example.com": {
					ResponseCode: 1000,
					Data: []struct {
						Ip       string `json:"ip"`
						Hostname string `json:"hostname"`
					}{
						{Hostname: "www", Ip: "203.0.113.10"},
					},
				},
			},
		}

		syncZones(client, map[string][]string{"example.com": {"www"}}, "203.0.113.10")
		assert.Empty(t, client.setCalls)
	})

	t.Run("Continues with next domain when fetching records fails", func(t *testing.T) {
		restoreLogger(t)
		log.SetOutput(io.Discard)

		client := &fakeDNSClient{
			getErrors: map[string]error{
				"broken.com": errors.New("timeout"),
			},
			getResponses: map[string]dh_api.DomainGetZonesResponse{
				"example.com": {ResponseCode: 1000},
			},
		}

		zones := map[string][]string{
			"broken.com":  {"www"},
			"example.com": {"api"},
		}

		syncZones(client, zones, "203.0.113.10")

		require.Len(t, client.setCalls, 1)
		assert.Equal(t, "example.com", client.setCalls[0].domain)
		assert.Equal(t, "api", client.setCalls[0].hostname)
	})
}

func TestRootCmdAndExecute(t *testing.T) {
	t.Run("RunE fails when config file does not exist", func(t *testing.T) {
		restoreLogger(t)
		prevConfigFile := configFile
		configFile = "/nonexistent/dinaip-config.yaml"
		t.Cleanup(func() { configFile = prevConfigFile })

		err := rootCmd.RunE(rootCmd, nil)
		assert.Error(t, err)
	})

	t.Run("Execute succeeds with help flag", func(t *testing.T) {
		rootCmd.SetArgs([]string{"--help"})
		rootCmd.SetOut(io.Discard)
		rootCmd.SetErr(io.Discard)
		t.Cleanup(func() {
			rootCmd.SetArgs(nil)
			rootCmd.SetOut(nil)
			rootCmd.SetErr(nil)
		})

		assert.NotPanics(t, func() { Execute() })
	})
}

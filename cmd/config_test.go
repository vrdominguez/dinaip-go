package cmd

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	log "github.com/sirupsen/logrus"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/vrdominguez/dinaip-go/config"
)

func TestRunConfig(t *testing.T) {
	fakePassword := func() ([]byte, error) {
		return []byte("secretPass"), nil
	}

	t.Run("Creates valid config file when none exists", func(t *testing.T) {
		restoreLogger(t)
		log.SetOutput(io.Discard)

		cfgPath := filepath.Join(t.TempDir(), "dinaip.yaml")
		input := strings.NewReader("myUser\nINFO\nSTDOUT\nexample.com\nwww\napi\ndone\ndone\n")

		err := runConfig(cfgPath, input, fakePassword)
		require.NoError(t, err)

		cfg, err := config.ReadConfig(cfgPath)
		require.NoError(t, err)
		assert.Equal(t, "myUser", cfg.Username)
		assert.Equal(t, "secretPass", cfg.Password)
		assert.Equal(t, "INFO", cfg.Logs.Level)
		assert.Equal(t, "STDOUT", cfg.Logs.Path)
		assert.Equal(t, []string{"www", "api"}, cfg.Zones["example.com"])
	})

	t.Run("Overwrites existing invalid config file", func(t *testing.T) {
		restoreLogger(t)
		log.SetOutput(io.Discard)

		cfgPath := filepath.Join(t.TempDir(), "dinaip.yaml")
		require.NoError(t, os.WriteFile(cfgPath, []byte("invalid: [yaml"), 0600))

		input := strings.NewReader("newUser\nDEBUG\nSTDOUT\ndone\n")
		err := runConfig(cfgPath, input, fakePassword)
		require.NoError(t, err)

		cfg, err := config.ReadConfig(cfgPath)
		require.NoError(t, err)
		assert.Equal(t, "newUser", cfg.Username)
		assert.Equal(t, "DEBUG", cfg.Logs.Level)
	})

	t.Run("Overwrites existing valid config file", func(t *testing.T) {
		restoreLogger(t)
		log.SetOutput(io.Discard)

		cfgPath := filepath.Join(t.TempDir(), "dinaip.yaml")
		initial := "username: old\npassword: old\nlogs:\n  path: STDOUT\n  level: INFO\nzones: {}\n"
		require.NoError(t, os.WriteFile(cfgPath, []byte(initial), 0600))

		input := strings.NewReader("updatedUser\nWARN\nSTDOUT\ndone\n")
		err := runConfig(cfgPath, input, fakePassword)
		require.NoError(t, err)

		cfg, err := config.ReadConfig(cfgPath)
		require.NoError(t, err)
		assert.Equal(t, "updatedUser", cfg.Username)
	})

	inputErrorCases := []struct {
		name    string
		input   string
		readPwd func() ([]byte, error)
		wantErr string
	}{
		{name: "Fails reading username", input: "", readPwd: fakePassword, wantErr: "cannot read username"},
		{name: "Fails reading password", input: "user\n", readPwd: func() ([]byte, error) { return nil, errors.New("tty error") }, wantErr: "cannot read password"},
		{name: "Fails reading log level", input: "user\n", readPwd: fakePassword, wantErr: "cannot read log level"},
		{name: "Fails reading log path", input: "user\nINFO\n", readPwd: fakePassword, wantErr: "cannot tead log path"},
		{name: "Fails reading domain", input: "user\nINFO\nSTDOUT\n", readPwd: fakePassword, wantErr: "cannot read domain"},
		{name: "Fails reading subdomain", input: "user\nINFO\nSTDOUT\nexample.com\n", readPwd: fakePassword, wantErr: "cannot read subdomain"},
	}

	for _, tc := range inputErrorCases {
		t.Run(tc.name, func(t *testing.T) {
			restoreLogger(t)
			log.SetOutput(io.Discard)

			cfgPath := filepath.Join(t.TempDir(), "dinaip.yaml")
			err := runConfig(cfgPath, strings.NewReader(tc.input), tc.readPwd)
			require.Error(t, err)
			assert.Contains(t, err.Error(), tc.wantErr)
		})
	}

	t.Run("Fails when config path cannot be written", func(t *testing.T) {
		restoreLogger(t)
		log.SetOutput(io.Discard)

		cfgPath := filepath.Join(t.TempDir(), "missing-dir", "dinaip.yaml")
		input := strings.NewReader("user\nINFO\nSTDOUT\ndone\n")

		err := runConfig(cfgPath, input, fakePassword)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "cannot write config file")
	})

	t.Run("Fails when generated config has invalid log level", func(t *testing.T) {
		restoreLogger(t)
		log.SetOutput(io.Discard)

		cfgPath := filepath.Join(t.TempDir(), "dinaip.yaml")
		input := strings.NewReader("user\nINVALID\nSTDOUT\ndone\n")

		err := runConfig(cfgPath, input, fakePassword)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "cannot set log level")
	})
}

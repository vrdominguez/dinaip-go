package config

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestReadConfig(t *testing.T) {
	t.Run("Configuration file can be read", func(t *testing.T) {
		configFile := filepath.Join("..", "__fixtures__", "dinaIP.yaml")
		config, err := ReadConfig(configFile)
		require.NoError(t, err)

		assert.Equal(t, "exampleUser", config.Username)
		assert.Equal(t, "examplePassword", config.Password)
		assert.Equal(t, []string{"www", "subdomain"}, config.Zones["example.com"])
		assert.Equal(t, []string{"zone"}, config.Zones["example.org"])
		assert.Equal(t, "/tmp/test-dinaip.log", config.Logs.Path)
		assert.Equal(t, "DEBUG", config.Logs.Level)
	})

	t.Run("Returns error when file does not exist", func(t *testing.T) {
		config, err := ReadConfig(filepath.Join(t.TempDir(), "nonexistent.yaml"))
		assert.Error(t, err)
		assert.Nil(t, config)
	})

	t.Run("Returns error when YAML is invalid", func(t *testing.T) {
		badFile := filepath.Join(t.TempDir(), "invalid.yaml")
		require.NoError(t, os.WriteFile(badFile, []byte("username: [unclosed"), 0600))

		config, err := ReadConfig(badFile)
		assert.Error(t, err)
		assert.Nil(t, config)
	})
}

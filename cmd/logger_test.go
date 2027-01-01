package cmd

import (
	"os"
	"path/filepath"
	"testing"

	log "github.com/sirupsen/logrus"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func restoreLogger(t *testing.T) {
	t.Helper()
	logger := log.StandardLogger()
	prevFormatter := logger.Formatter
	prevLevel := logger.Level
	prevOut := logger.Out
	prevConfig := configuration

	t.Cleanup(func() {
		logger.SetFormatter(prevFormatter)
		logger.SetLevel(prevLevel)
		logger.SetOutput(prevOut)
		configuration = prevConfig
	})
}

func TestInitializeLogger(t *testing.T) {
	t.Run("Reads config and writes logs to file", func(t *testing.T) {
		restoreLogger(t)

		logPath := filepath.Join(t.TempDir(), "dinaip.log")
		cfgPath := filepath.Join(t.TempDir(), "config.yaml")
		cfgContent := "username: exampleUser\npassword: examplePassword\nlogs:\n  path: " + logPath + "\n  level: DEBUG\nzones:\n  example.com:\n    - www\n"
		require.NoError(t, os.WriteFile(cfgPath, []byte(cfgContent), 0600))

		err := initializeLogger(cfgPath)
		require.NoError(t, err)

		assert.IsType(t, &log.JSONFormatter{}, log.StandardLogger().Formatter)
		assert.Equal(t, log.DebugLevel, log.StandardLogger().Level)

		logOutput, ok := log.StandardLogger().Out.(*os.File)
		require.True(t, ok)
		t.Cleanup(func() { _ = logOutput.Close() })
		assert.Equal(t, logPath, logOutput.Name())
	})

	t.Run("Loads project fixture config", func(t *testing.T) {
		restoreLogger(t)

		configFile := filepath.Join("..", "__fixtures__", "dinaIP.yaml")
		err := initializeLogger(configFile)
		require.NoError(t, err)

		assert.IsType(t, &log.JSONFormatter{}, log.StandardLogger().Formatter)
		assert.Equal(t, log.DebugLevel, log.StandardLogger().Level)

		logOutput, ok := log.StandardLogger().Out.(*os.File)
		require.True(t, ok)
		t.Cleanup(func() {
			_ = logOutput.Close()
			_ = os.Remove(logOutput.Name())
		})
		assert.Equal(t, "/tmp/test-dinaip.log", logOutput.Name())
	})

	t.Run("Keeps existing output when log path is STDOUT", func(t *testing.T) {
		restoreLogger(t)

		initialOut := log.StandardLogger().Out
		cfgPath := filepath.Join(t.TempDir(), "config.yaml")
		cfgContent := "username: u\npassword: p\nlogs:\n  path: STDOUT\n  level: WARN\nzones: {}\n"
		require.NoError(t, os.WriteFile(cfgPath, []byte(cfgContent), 0600))

		err := initializeLogger(cfgPath)
		require.NoError(t, err)

		assert.Equal(t, log.WarnLevel, log.StandardLogger().Level)
		assert.Equal(t, initialOut, log.StandardLogger().Out)
	})

	t.Run("Fails when config file does not exist", func(t *testing.T) {
		restoreLogger(t)

		err := initializeLogger(filepath.Join(t.TempDir(), "missing.yaml"))
		assert.Error(t, err)
	})

	t.Run("Fails when log level is invalid", func(t *testing.T) {
		restoreLogger(t)

		cfgPath := filepath.Join(t.TempDir(), "config.yaml")
		cfgContent := "username: u\npassword: p\nlogs:\n  path: STDOUT\n  level: NOPE\nzones: {}\n"
		require.NoError(t, os.WriteFile(cfgPath, []byte(cfgContent), 0600))

		err := initializeLogger(cfgPath)
		assert.Error(t, err)
	})

	t.Run("Fails when log file cannot be created", func(t *testing.T) {
		restoreLogger(t)

		missingDirLog := filepath.Join(t.TempDir(), "missing-dir", "dinaip.log")
		cfgPath := filepath.Join(t.TempDir(), "config.yaml")
		cfgContent := "username: u\npassword: p\nlogs:\n  path: " + missingDirLog + "\n  level: INFO\nzones: {}\n"
		require.NoError(t, os.WriteFile(cfgPath, []byte(cfgContent), 0600))

		err := initializeLogger(cfgPath)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "cannot create logs file")
	})
}

func TestConvertLogLevel(t *testing.T) {
	tests := []struct {
		name     string
		input    string
		expected log.Level
		wantErr  bool
	}{
		{name: "DEBUG uppercase", input: "DEBUG", expected: log.DebugLevel},
		{name: "debug lowercase", input: "debug", expected: log.DebugLevel},
		{name: "INFO", input: "INFO", expected: log.InfoLevel},
		{name: "WARN", input: "WARN", expected: log.WarnLevel},
		{name: "WARNING mixed case", input: "Warning", expected: log.WarnLevel},
		{name: "ERROR", input: "ERROR", expected: log.ErrorLevel},
		{name: "FATAL", input: "FATAL", expected: log.FatalLevel},
		{name: "PANIC", input: "PANIC", expected: log.PanicLevel},
		{name: "invalid defaults to INFO with error", input: "INVALID", expected: log.InfoLevel, wantErr: true},
		{name: "empty defaults to INFO with error", input: "", expected: log.InfoLevel, wantErr: true},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			level, err := convertLogLevel(tc.input)
			if tc.wantErr {
				assert.Error(t, err)
			} else {
				assert.NoError(t, err)
			}
			assert.Equal(t, tc.expected, level)
		})
	}
}

func TestConvertToLogrusFields(t *testing.T) {
	t.Run("Copies all map entries", func(t *testing.T) {
		fields := map[string]string{
			"key1": "value1",
			"key2": "value2",
		}

		expectedFields := log.Fields{
			"key1": "value1",
			"key2": "value2",
		}

		assert.Equal(t, expectedFields, convertToLogrusFields(fields))
	})

	t.Run("Handles empty map", func(t *testing.T) {
		assert.Equal(t, log.Fields{}, convertToLogrusFields(map[string]string{}))
	})
}

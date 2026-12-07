package config

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"

	"github.com/caarlos0/env/v11"
	"gopkg.in/yaml.v3"
)

// load overwrites cfg, which holds the defaults, with the YAML file and then with environment variables.
// The file path is taken from the variable pathEnv, or defaultPath when it is not set.
// A missing file is an error only when pathEnv is set. It returns the path of the file read, or "" if none.
func load(cfg any, pathEnv, defaultPath string) (string, error) {
	path := os.Getenv(pathEnv)
	explicit := path != ""
	if !explicit {
		path = defaultPath
	}

	data, err := os.ReadFile(path)
	switch {
	case err == nil:
		if err := decodeYAML(data, cfg); err != nil {
			return "", fmt.Errorf("failed to parse config file %s: %w", path, err)
		}
	case !explicit && errors.Is(err, fs.ErrNotExist):
		path = ""
	default:
		return "", fmt.Errorf("failed to read config file: %w", err)
	}

	if err := env.Parse(cfg); err != nil {
		return "", fmt.Errorf("failed to parse environment variables: %w", err)
	}
	return path, nil
}

func decodeYAML(data []byte, cfg any) error {
	dec := yaml.NewDecoder(bytes.NewReader(data))
	// Reject unknown keys so that a misspelled key is not silently ignored
	dec.KnownFields(true)
	if err := dec.Decode(cfg); err != nil && !errors.Is(err, io.EOF) {
		return err
	}
	return nil
}

// Package settings keeps the preferences of the user in a small JSON file.
package settings

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
)

// DefaultPorts are tried in this order if the user chose none. They lie below
// the range from which systems take ports for outgoing connections.
var DefaultPorts = []int{5715, 5787, 8757, 8715, 1587, 1557}

// AnyPort stands for any free port.
const AnyPort = 0

const maxPorts = 20

// ErrDamaged reports that the settings file exists but has invalid content.
var ErrDamaged = errors.New("damaged settings")

// Settings holds the saved preferences. Zero values are not set.
type Settings struct {
	Ports []int `json:"port,omitempty"` // for the live report, in the order to try
	// Limits lets the live report run the tools to show their usage limits. It is
	// off by default, as the tools contact their vendors for it. Nil means that
	// the user has not chosen yet.
	Limits *bool `json:"limits,omitempty"`
}

// DefaultPath returns the path of the settings file.
func DefaultPath() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", fmt.Errorf("locate settings: %w", err)
	}
	return filepath.Join(dir, "burnmint", "config.json"), nil
}

// Load reads the settings at path. A missing file yields empty settings, and
// invalid content ErrDamaged.
func Load(path string) (Settings, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return Settings{}, nil
	}
	if err != nil {
		return Settings{}, fmt.Errorf("read settings: %w", err)
	}
	var s Settings
	decoder := json.NewDecoder(bytes.NewReader(bytes.TrimPrefix(data, []byte("\ufeff")))) // some editors add a mark
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&s); err != nil {
		return Settings{}, fmt.Errorf("%w in %s: %w", ErrDamaged, path, err)
	}
	if _, err := decoder.Token(); !errors.Is(err, io.EOF) {
		return Settings{}, fmt.Errorf("%w in %s: unexpected text after the settings", ErrDamaged, path)
	}
	if err := checkPorts(s.Ports); err != nil {
		return Settings{}, fmt.Errorf("%w in %s: port %w", ErrDamaged, path, err)
	}
	return s, nil
}

// Save writes the settings to path. It replaces the file as a whole, so that it
// is never left incomplete.
func (s Settings) Save(path string) error {
	data, err := json.Marshal(s)
	if err != nil {
		return fmt.Errorf("save settings: %w", err)
	}
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("save settings: %w", err)
	}
	temp, err := os.CreateTemp(dir, "config-*.tmp")
	if err != nil {
		return fmt.Errorf("save settings: %w", err)
	}
	defer os.Remove(temp.Name()) // fails once the file has its final name
	_, err = temp.Write(append(data, '\n'))
	if err := errors.Join(err, temp.Close()); err != nil {
		return fmt.Errorf("save settings: %w", err)
	}
	if err := os.Rename(temp.Name(), path); err != nil {
		return fmt.Errorf("save settings: %w", err)
	}
	return nil
}

// ParsePorts parses a list of ports such as "5715,8080". Repeated ports count
// once.
func ParsePorts(s string) ([]int, error) {
	var ports []int
	for field := range strings.SplitSeq(s, ",") {
		port, err := strconv.Atoi(strings.TrimSpace(field))
		if err != nil {
			return nil, errors.New("must be a port or a list like 5715,8080")
		}
		if !slices.Contains(ports, port) {
			ports = append(ports, port)
		}
	}
	return ports, checkPorts(ports)
}

// FormatPorts is the inverse of ParsePorts.
func FormatPorts(ports []int) string {
	fields := make([]string, len(ports))
	for i, port := range ports {
		fields[i] = strconv.Itoa(port)
	}
	return strings.Join(fields, ",")
}

// blocked lists the ports above 1023 that browsers refuse to open, because
// other protocols use them: https://fetch.spec.whatwg.org/#port-blocking
var blocked = []int{
	1719, 1720, 1723, 2049, 3659, 4045, 4190, 5060, 5061, 6000, 6566, 6665, 6666, 6667, 6668, 6669, 6679, 6697, 10080,
}

func checkPorts(ports []int) error {
	if len(ports) > maxPorts {
		return fmt.Errorf("must list at most %d ports", maxPorts)
	}
	for _, port := range ports {
		if port != AnyPort && (port < 1024 || port > 65535) {
			return fmt.Errorf("must be between 1024 and 65535, or 0 for any free port, not %d", port)
		}
		if slices.Contains(blocked, port) {
			return fmt.Errorf("must not be %d, which browsers block", port)
		}
	}
	return nil
}

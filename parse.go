package main

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"gopkg.in/yaml.v3"
)

// ComposeInfo holds the parsed metadata from a compose file.
type ComposeInfo struct {
	Name             string
	SourcePath       string
	ExternalNetworks []string
	// Autostart is false when the compose file sets
	// x-compose-systemd-disable: true. The unit is still generated so it can
	// be started manually, but no default.target.wants symlink is created.
	Autostart bool
	// StopMode is "down" (default) or "stop", set via
	// x-compose-systemd-stop: stop|down.
	StopMode string
	// SecretProvider and SecretRef are set by x-compose-systemd-secrets:
	// provider or provider:ref. The provider is passed to the secrets hook;
	// this generator never knows how to talk to a secrets manager itself.
	SecretProvider string
	SecretRef      string
}

// composeFile is a minimal representation of a Docker Compose file.
type composeFile struct {
	Name     string                       `yaml:"name"`
	Networks map[string]composeNetworkDef `yaml:"networks"`

	XDisable bool   `yaml:"x-compose-systemd-disable"`
	XStop    string `yaml:"x-compose-systemd-stop"`
	XSecrets string `yaml:"x-compose-systemd-secrets"`
}

var validSecretProvider = regexp.MustCompile(`^[A-Za-z0-9_-]+$`)
var validSecretRef = regexp.MustCompile(`^[A-Za-z0-9_.:/-]+$`)

type composeNetworkDef struct {
	External bool `yaml:"external"`
}

var validUnitName = regexp.MustCompile(`^[a-zA-Z0-9_-]+$`)

// sanitizeUnitName coerces name into a safe systemd unit basename.
// Returns "" if nothing usable remains.
func sanitizeUnitName(name string) string {
	name = strings.TrimSpace(name)
	if validUnitName.MatchString(name) {
		return name
	}
	var b strings.Builder
	lastDash := false
	for _, r := range name {
		ok := (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') ||
			(r >= '0' && r <= '9') || r == '_' || r == '-'
		if ok {
			b.WriteRune(r)
			lastDash = false
		} else if !lastDash && b.Len() > 0 {
			b.WriteByte('-')
			lastDash = true
		}
	}
	return strings.Trim(b.String(), "-")
}

// parseComposeFile reads a compose YAML and extracts name + external networks.
func parseComposeFile(path string) (*ComposeInfo, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}

	var cf composeFile
	if err := yaml.Unmarshal(data, &cf); err != nil {
		return nil, err
	}

	name := cf.Name
	if name == "" {
		// Fallback: filename without extension.
		base := filepath.Base(path)
		name = strings.TrimSuffix(base, filepath.Ext(base))
	}
	name = sanitizeUnitName(name)
	if name == "" {
		return nil, fmt.Errorf("cannot derive a valid unit name")
	}

	var extNets []string
	for netName, netDef := range cf.Networks {
		if netDef.External {
			extNets = append(extNets, netName)
		}
	}

	stopMode := "down"
	switch strings.ToLower(strings.TrimSpace(cf.XStop)) {
	case "", "down":
	case "stop":
		stopMode = "stop"
	default:
		fmt.Fprintf(os.Stderr, "compose-systemd-generator: %s: ignoring invalid x-compose-systemd-stop %q (want stop|down)\n", path, cf.XStop)
	}

	var secretProvider, secretRef string
	if spec := strings.TrimSpace(cf.XSecrets); spec != "" {
		secretProvider = spec
		if i := strings.Index(spec, ":"); i >= 0 {
			secretProvider = strings.TrimSpace(spec[:i])
			secretRef = strings.TrimSpace(spec[i+1:])
		}
		if !validSecretProvider.MatchString(secretProvider) {
			return nil, fmt.Errorf("invalid x-compose-systemd-secrets provider %q", secretProvider)
		}
		if secretRef == "" {
			secretRef = name
		}
		if !validSecretRef.MatchString(secretRef) {
			return nil, fmt.Errorf("invalid x-compose-systemd-secrets ref %q", secretRef)
		}
	}

	return &ComposeInfo{
		Name:             name,
		SourcePath:       path,
		ExternalNetworks: extNets,
		Autostart:        !cf.XDisable,
		StopMode:         stopMode,
		SecretProvider:   secretProvider,
		SecretRef:        secretRef,
	}, nil
}

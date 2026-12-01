package profile

import (
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"

	"github.com/aws/aws-sdk-go-v2/config"
)

// ListAWSProfiles returns the names in the local AWS shared files. The SDK
// resolves all profile settings and credentials when a connection uses one.
func (s *Service) ListAWSProfiles() ([]string, error) {
	names := make(map[string]struct{})
	configPath := os.Getenv("AWS_CONFIG_FILE")
	if configPath == "" {
		configPath = config.DefaultSharedConfigFilename()
	}
	credentialsPath := os.Getenv("AWS_SHARED_CREDENTIALS_FILE")
	if credentialsPath == "" {
		credentialsPath = config.DefaultSharedCredentialsFilename()
	}
	if err := readAWSProfileNames(configPath, true, names); err != nil {
		return nil, err
	}
	if err := readAWSProfileNames(credentialsPath, false, names); err != nil {
		return nil, err
	}
	result := make([]string, 0, len(names))
	for name := range names {
		result = append(result, name)
	}
	slices.Sort(result)
	return result, nil
}

func readAWSProfileNames(path string, sharedConfig bool, names map[string]struct{}) error {
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("read AWS profiles: %w", err)
	}
	for line := range strings.SplitSeq(strings.TrimPrefix(string(data), "\uFEFF"), "\n") {
		if i := strings.IndexAny(line, "#;"); i >= 0 {
			line = line[:i]
		}
		line = strings.TrimSpace(line)
		if !strings.HasPrefix(line, "[") || !strings.HasSuffix(line, "]") {
			continue
		}
		name := strings.TrimSpace(line[1 : len(line)-1])
		if i := strings.IndexAny(name, " \t"); i >= 0 {
			kind, rest := name[:i], strings.TrimLeft(name[i:], " \t")
			if sharedConfig && kind == "profile" {
				name = rest
			} else if sharedConfig || kind == "profile" || kind == "sso-session" || kind == "services" {
				continue
			} else {
				name = kind + " " + rest
			}
		} else if sharedConfig && !strings.EqualFold(name, "default") {
			continue
		}
		if name != "" {
			names[name] = struct{}{}
		}
	}
	return nil
}

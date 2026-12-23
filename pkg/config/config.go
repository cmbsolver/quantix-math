package config

import (
	"encoding/json"
	"fmt"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

// AppConfig represents the application configuration.
type AppConfig struct {
	ExistingHash  string `json:"existing_hash"`
	IRISHost      string `json:"iris_host"`
	IRISPort      string `json:"iris_port"`
	IRISNamespace string `json:"iris_namespace"`
	IRISUsername  string `json:"iris_username"`
	IRISPassword  string `json:"-"`
}

var irisNamePattern = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_]*$`)

func defaultConfig() AppConfig {
	return AppConfig{
		ExistingHash:  "36367763ab73783c7af284446c59466b4cd653239a311cb7116d4618dee09a8425893dc7500b464fdaf1672d7bef5e891c6e2274568926a49fb4f45132c2a8b4",
		IRISHost:      "127.0.0.1",
		IRISPort:      "1972",
		IRISNamespace: "QUANTIX",
		IRISUsername:  "quantix_app",
	}
}

// getConfigFilePath returns the path to the configuration file.
func getConfigFilePath() (string, error) {
	return filepath.Join("./settings", "appsettings.json"), nil
}

// LoadConfig reads the configuration file and returns the AppConfig struct.
func LoadConfig() (*AppConfig, error) {
	configFilePath, err := getConfigFilePath()
	if err != nil {
		return nil, err
	}

	// Check if the config file exists
	if _, err := os.Stat(configFilePath); os.IsNotExist(err) {
		// If the config file does not exist, create a default config
		err = CreateDefaultConfig()
		if err != nil {
			return nil, err
		}
	}

	data, err := os.ReadFile(configFilePath)
	if err != nil {
		return nil, err
	}

	config := defaultConfig()
	err = json.Unmarshal(data, &config)
	if err != nil {
		return nil, err
	}
	config.applyEnvironment()

	return &config, nil
}

func (config *AppConfig) applyEnvironment() {
	for _, setting := range []struct {
		name   string
		target *string
	}{
		{"QUANTIX_IRIS_HOST", &config.IRISHost},
		{"QUANTIX_IRIS_PORT", &config.IRISPort},
		{"QUANTIX_IRIS_NAMESPACE", &config.IRISNamespace},
		{"QUANTIX_IRIS_USERNAME", &config.IRISUsername},
		{"QUANTIX_IRIS_PASSWORD", &config.IRISPassword},
	} {
		if value, ok := os.LookupEnv(setting.name); ok {
			*setting.target = value
		}
	}
}

// IRISDSN returns the URL-escaped connection string for the configured IRIS instance.
func (config AppConfig) IRISDSN() (string, error) {
	if config.IRISPassword == "" {
		return "", fmt.Errorf("IRIS password is required; set QUANTIX_IRIS_PASSWORD")
	}
	if strings.TrimSpace(config.IRISHost) != config.IRISHost || strings.ContainsAny(config.IRISHost, "/?#@") || config.IRISHost == "" {
		return "", fmt.Errorf("invalid IRIS host")
	}
	port, err := strconv.Atoi(config.IRISPort)
	if err != nil || port < 1 || port > 65535 {
		return "", fmt.Errorf("invalid IRIS port")
	}
	if !irisNamePattern.MatchString(config.IRISNamespace) {
		return "", fmt.Errorf("invalid IRIS namespace")
	}
	if config.IRISUsername == "" {
		return "", fmt.Errorf("IRIS username is required")
	}

	host := strings.TrimPrefix(strings.TrimSuffix(config.IRISHost, "]"), "[")
	connectionURL := url.URL{
		Scheme: "iris",
		User:   url.UserPassword(config.IRISUsername, config.IRISPassword),
		Host:   net.JoinHostPort(host, strconv.Itoa(port)),
		Path:   "/" + config.IRISNamespace,
	}
	return connectionURL.String(), nil
}

// CreateDefaultConfig creates a default configuration file.
func CreateDefaultConfig() error {
	configFilePath, err := getConfigFilePath()
	if err != nil {
		return err
	}

	configDir := filepath.Dir(configFilePath)
	if _, err := os.Stat(configDir); os.IsNotExist(err) {
		err = os.MkdirAll(configDir, 0755)
		if err != nil {
			return err
		}
	}

	data, err := json.MarshalIndent(defaultConfig(), "", "  ")
	if err != nil {
		return err
	}

	err = os.WriteFile(configFilePath, data, 0644)
	if err != nil {
		return err
	}

	return nil
}

// UpdateConfig updates a specific field in the configuration file and saves it.
func UpdateConfig(key string, value interface{}) error {
	configFilePath, err := getConfigFilePath()
	if err != nil {
		return err
	}

	data, err := os.ReadFile(configFilePath)
	if err != nil {
		return err
	}

	config := defaultConfig()
	err = json.Unmarshal(data, &config)
	if err != nil {
		return err
	}

	switch key {
	case "ExistingHash":
		config.ExistingHash = value.(string)
	case "IRISHost":
		config.IRISHost = value.(string)
	case "IRISPort":
		config.IRISPort = value.(string)
	case "IRISNamespace":
		config.IRISNamespace = value.(string)
	case "IRISUsername":
		config.IRISUsername = value.(string)
	default:
		return fmt.Errorf("unknown configuration key: %s", key)
	}

	data, err = json.MarshalIndent(config, "", "  ")
	if err != nil {
		return err
	}

	err = os.WriteFile(configFilePath, data, 0644)
	if err != nil {
		return err
	}

	return nil
}

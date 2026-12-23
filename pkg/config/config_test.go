package config

import (
	"net/url"
	"testing"
)

func TestDefaultConfig(t *testing.T) {
	config := defaultConfig()
	if config.IRISHost != "127.0.0.1" || config.IRISPort != "1972" || config.IRISNamespace != "QUANTIX" || config.IRISUsername != "quantix_app" {
		t.Fatalf("unexpected IRIS defaults: %+v", config)
	}
}

func TestApplyEnvironment(t *testing.T) {
	t.Setenv("QUANTIX_IRIS_HOST", "iris-db")
	t.Setenv("QUANTIX_IRIS_PORT", "1973")
	t.Setenv("QUANTIX_IRIS_NAMESPACE", "DEV")
	t.Setenv("QUANTIX_IRIS_USERNAME", "dev_user")
	t.Setenv("QUANTIX_IRIS_PASSWORD", "dev-password")

	config := defaultConfig()
	config.applyEnvironment()
	if config.IRISHost != "iris-db" || config.IRISPort != "1973" || config.IRISNamespace != "DEV" || config.IRISUsername != "dev_user" || config.IRISPassword != "dev-password" {
		t.Fatalf("environment did not override defaults: %+v", config)
	}
}

func TestIRISDSNRequiresPassword(t *testing.T) {
	if _, err := defaultConfig().IRISDSN(); err == nil {
		t.Fatal("expected missing password to fail")
	}
}

func TestIRISDSNEscapesCredentials(t *testing.T) {
	config := defaultConfig()
	config.IRISPassword = "p@ss:/word?x=1&percent%"

	dsn, err := config.IRISDSN()
	if err != nil {
		t.Fatalf("IRISDSN returned error: %v", err)
	}
	parsed, err := url.Parse(dsn)
	if err != nil {
		t.Fatalf("failed to parse generated DSN: %v", err)
	}
	password, ok := parsed.User.Password()
	if !ok || password != config.IRISPassword {
		t.Fatalf("generated DSN did not preserve password: %q", password)
	}
	if parsed.Host != "127.0.0.1:1972" || parsed.Path != "/QUANTIX" {
		t.Fatalf("unexpected DSN target: %s", dsn)
	}
}

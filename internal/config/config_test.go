package config

import "testing"

func TestAssistantConfiguration(t *testing.T) {
	for _, tc := range []struct {
		name, base, key, model string
		timeout, rate          int
		invalid                bool
	}{
		{"disabled", "", "", "", 40, 10, false},
		{"compatible HTTPS", "https://api.example.test/v1", "test", "model", 40, 10, false},
		{"local provider", "http://127.0.0.1:9000/v1", "test", "model", 40, 10, false},
		{"partial configuration", "https://api.example.test/v1", "test", "", 40, 10, true},
		{"remote cleartext", "http://api.example.test/v1", "test", "model", 40, 10, true},
		{"URL credentials", "https://user:password@example.test/v1", "test", "model", 40, 10, true},
		{"query", "https://api.example.test/v1?key=private", "test", "model", 40, 10, true},
		{"header injection", "https://api.example.test/v1", "test\r\nX-Extra: value", "model", 40, 10, true},
		{"excessive timeout", "https://api.example.test/v1", "test", "model", 61, 10, true},
		{"excessive rate", "https://api.example.test/v1", "test", "model", 40, 121, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := Config{AssistantBaseURL: tc.base, AssistantAPIKey: tc.key, AssistantModel: tc.model, AssistantTimeoutSeconds: tc.timeout, AssistantRateLimit: tc.rate}
			if (c.validateAssistant() != nil) != tc.invalid {
				t.Fatal("unexpected assistant configuration validation")
			}
		})
	}
}

func TestOIDCConfiguration(t *testing.T) {
	for _, tc := range []struct {
		name, issuer, id, secret, provider string
		invalid                            bool
	}{
		{"disabled", "", "", "", "OpenID Connect", false},
		{"HTTPS provider", "https://accounts.example.test/tenant", "client", "secret", "Example", false},
		{"loopback provider", "http://127.0.0.1:9000", "client", "secret", "Local", false},
		{"partial configuration", "https://accounts.example.test", "client", "", "Example", true},
		{"remote cleartext", "http://accounts.example.test", "client", "secret", "Example", true},
		{"URL credentials", "https://user:password@accounts.example.test", "client", "secret", "Example", true},
		{"query", "https://accounts.example.test?tenant=private", "client", "secret", "Example", true},
		{"credential header injection", "https://accounts.example.test", "client\r\nX-Extra: value", "secret", "Example", true},
		{"empty provider name", "https://accounts.example.test", "client", "secret", " ", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := Config{OIDCIssuerURL: tc.issuer, OIDCClientID: tc.id, OIDCClientSecret: tc.secret, OIDCProviderName: tc.provider}
			if (c.validateOIDC() != nil) != tc.invalid {
				t.Fatal("unexpected OIDC configuration validation")
			}
		})
	}
}

func TestConfigurationBoundaries(t *testing.T) {
	for _, tc := range []struct {
		name    string
		preview bool
		env     map[string]string
		wantErr bool
	}{
		{"preview needs no credentials", true, nil, false},
		{"preview cannot be exposed", true, map[string]string{"HTTP_ADDR": "0.0.0.0:8080"}, true},
		{"database mode requires credentials", false, nil, true},
		{"local database", false, map[string]string{"MYSQL_USER": "test", "MYSQL_PASSWORD": "local-test"}, false},
		{"invalid port", false, map[string]string{"MYSQL_USER": "test", "MYSQL_PASSWORD": "local-test", "MYSQL_PORT": "0"}, true},
		{"remote database needs TLS", false, map[string]string{"MYSQL_USER": "test", "MYSQL_PASSWORD": "local-test", "MYSQL_HOST": "db.example.com"}, true},
		{"remote TLS database", false, map[string]string{"MYSQL_USER": "test", "MYSQL_PASSWORD": "local-test", "MYSQL_HOST": "db.example.com", "MYSQL_TLS": "true"}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			for _, key := range []string{"HTTP_ADDR", "MYSQL_HOST", "MYSQL_PORT", "MYSQL_DATABASE", "MYSQL_USER", "MYSQL_PASSWORD", "MYSQL_TLS"} {
				t.Setenv(key, "")
			}
			for k, v := range tc.env {
				t.Setenv(k, v)
			}
			_, err := Load(tc.preview)
			if (err != nil) != tc.wantErr {
				t.Fatalf("unexpected configuration result: %v", err)
			}
		})
	}
}

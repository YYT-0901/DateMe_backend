package config

import "testing"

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

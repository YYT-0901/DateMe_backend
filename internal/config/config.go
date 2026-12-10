package config

import (
	"crypto/rsa"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"errors"
	"net"
	"net/mail"
	"net/url"
	"os"
	"strconv"
	"strings"
)

type Config struct {
	AssistantAPIKey, AssistantBaseURL, AssistantModel                              string
	AssistantTimeoutSeconds, AssistantRateLimit                                    int
	OIDCIssuerURL, OIDCClientID, OIDCClientSecret, OIDCProviderName                string
	HTTPAddr                                                                       string
	MySQLHost                                                                      string
	MySQLPort                                                                      string
	MySQLDatabase                                                                  string
	MySQLUser                                                                      string
	MySQLPassword                                                                  string
	MySQLTLS                                                                       string
	AppSecret                                                                      string
	PublicURL                                                                      string
	SMTPHost                                                                       string
	SMTPPort                                                                       string
	SMTPFrom                                                                       string
	SMTPUser                                                                       string
	SMTPPassword                                                                   string
	SMTPTLS                                                                        string
	CookieSecure                                                                   bool
	AITokenSecret                                                                  string
	AITrustLoopbackProxy                                                           bool
	AITrustNgrokProxy                                                              bool
	AIReadLimit, AIWriteLimit, AIOwnerReadLimit, AIOwnerWriteLimit, AIInvalidLimit int
	FCMCredentialsFile                                                             string
	FCMProjectID                                                                   string
	FCMClientEmail                                                                 string
	FCMPrivateKey                                                                  string
	FCMTokenURL                                                                    string
	FCMAPIBaseURL                                                                  string
}

// ValidateApp is separate from connection validation so explicit migrations do
// not require an SMTP transport or session/verification secret.
func (c Config) ValidateApp() error {
	if err := c.validateAssistant(); err != nil {
		return err
	}
	if err := c.validateOIDC(); err != nil {
		return err
	}
	if err := c.validateFCM(); err != nil {
		return err
	}
	if len(c.AppSecret) < 32 {
		return errors.New("APP_SECRET must contain at least 32 bytes; run scripts/init-local.py for a local key")
	}
	if c.AITokenSecret != "" && len(c.AITokenSecret) < 32 {
		return errors.New("AI_TOKEN_SECRET must contain at least 32 bytes")
	}
	u, err := url.Parse(c.PublicURL)
	if err != nil || u.Host == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || u.Path != "" && u.Path != "/" {
		return errors.New("PUBLIC_URL must be an origin URL")
	}
	if u.Scheme != "https" && u.Scheme != "http" {
		return errors.New("PUBLIC_URL must use http or https")
	}
	ip := net.ParseIP(u.Hostname())
	local := u.Hostname() == "localhost" || ip != nil && ip.IsLoopback()
	if u.Scheme == "https" && !local && !c.CookieSecure {
		return errors.New("HTTPS PUBLIC_URL requires COOKIE_SECURE=true")
	}
	if c.AITrustNgrokProxy {
		if c.AITrustLoopbackProxy {
			return errors.New("enable only one AI proxy trust mode")
		}
		host, _, _ := net.SplitHostPort(c.HTTPAddr)
		if !net.ParseIP(host).IsLoopback() || u.Scheme != "https" || !c.CookieSecure {
			return errors.New("AI_TRUST_NGROK_PROXY requires a loopback IP in HTTP_ADDR, an HTTPS PUBLIC_URL and COOKIE_SECURE=true")
		}
	}
	if c.SMTPTLS != "none" && c.SMTPTLS != "starttls" && c.SMTPTLS != "tls" {
		return errors.New("SMTP_TLS must be none, starttls or tls")
	}
	smtpIP := net.ParseIP(c.SMTPHost)
	if c.SMTPTLS == "none" && c.SMTPHost != "localhost" && (smtpIP == nil || !smtpIP.IsLoopback()) {
		return errors.New("remote SMTP requires verified TLS")
	}
	if _, err := mail.ParseAddress(c.SMTPFrom); err != nil {
		return errors.New("SMTP_FROM must be a mailbox address")
	}
	if c.SMTPFrom == "" || strings.ContainsAny(c.SMTPFrom, "\r\n<>") {
		return errors.New("SMTP_FROM must contain only an email address")
	}
	port, err := strconv.Atoi(c.SMTPPort)
	if err != nil || port < 1 || port > 65535 {
		return errors.New("SMTP_PORT must be valid")
	}
	return nil
}

func Load(preview bool) (Config, error) {
	c := Config{
		AssistantAPIKey:         os.Getenv("AI_API_KEY"),
		AssistantBaseURL:        value("AI_BASE_URL", "https://api.openai.com/v1"),
		AssistantModel:          os.Getenv("AI_MODEL"),
		AssistantTimeoutSeconds: 40,
		AssistantRateLimit:      10,
		OIDCIssuerURL:           os.Getenv("OIDC_ISSUER_URL"),
		OIDCClientID:            os.Getenv("OIDC_CLIENT_ID"),
		OIDCClientSecret:        os.Getenv("OIDC_CLIENT_SECRET"),
		OIDCProviderName:        value("OIDC_PROVIDER_NAME", "OpenID Connect"),
		HTTPAddr:                value("HTTP_ADDR", "127.0.0.1:8080"),
		MySQLHost:               value("MYSQL_HOST", "127.0.0.1"),
		MySQLPort:               value("MYSQL_PORT", "3306"),
		MySQLDatabase:           value("MYSQL_DATABASE", "dateme"),
		MySQLUser:               os.Getenv("MYSQL_USER"),
		MySQLPassword:           os.Getenv("MYSQL_PASSWORD"),
		MySQLTLS:                value("MYSQL_TLS", "false"),
		AppSecret:               os.Getenv("APP_SECRET"),
		PublicURL:               value("PUBLIC_URL", "http://127.0.0.1:8080"),
		SMTPHost:                value("SMTP_HOST", "127.0.0.1"),
		SMTPPort:                value("SMTP_PORT", "1025"),
		SMTPFrom:                value("SMTP_FROM", "noreply@dateme.local"),
		SMTPUser:                os.Getenv("SMTP_USER"),
		SMTPPassword:            os.Getenv("SMTP_PASSWORD"),
		SMTPTLS:                 value("SMTP_TLS", "none"),
		CookieSecure:            value("COOKIE_SECURE", "false") == "true",
		AITokenSecret:           os.Getenv("AI_TOKEN_SECRET"),
		AITrustLoopbackProxy:    os.Getenv("AI_TRUST_LOOPBACK_PROXY") == "true",
		AITrustNgrokProxy:       os.Getenv("AI_TRUST_NGROK_PROXY") == "true",
		FCMCredentialsFile:      strings.TrimSpace(os.Getenv("FCM_CREDENTIALS_FILE")),
		FCMProjectID:            strings.TrimSpace(os.Getenv("FCM_PROJECT_ID")),
		FCMClientEmail:          strings.TrimSpace(os.Getenv("FCM_CLIENT_EMAIL")),
		FCMPrivateKey:           strings.ReplaceAll(strings.TrimSpace(os.Getenv("FCM_PRIVATE_KEY")), `\n`, "\n"),
		FCMTokenURL:             value("FCM_TOKEN_URL", "https://oauth2.googleapis.com/token"),
		FCMAPIBaseURL:           strings.TrimRight(value("FCM_API_BASE_URL", "https://fcm.googleapis.com"), "/"),
	}
	if !preview && c.FCMCredentialsFile != "" {
		if err := c.loadFCMCredentialsFile(); err != nil {
			return Config{}, err
		}
	}
	if _, _, err := net.SplitHostPort(c.HTTPAddr); err != nil {
		return Config{}, errors.New("HTTP_ADDR must be host:port")
	}
	if preview {
		host, _, _ := net.SplitHostPort(c.HTTPAddr)
		ip := net.ParseIP(host)
		if ip == nil || !ip.IsLoopback() {
			return Config{}, errors.New("preview requires a loopback HTTP_ADDR")
		}
		return c, nil
	}
	for key, target := range map[string]*int{
		"AI_TIMEOUT_SECONDS": &c.AssistantTimeoutSeconds, "AI_CHAT_RATE_LIMIT": &c.AssistantRateLimit,
		"AI_READ_LIMIT": &c.AIReadLimit, "AI_WRITE_LIMIT": &c.AIWriteLimit,
		"AI_OWNER_READ_LIMIT": &c.AIOwnerReadLimit, "AI_OWNER_WRITE_LIMIT": &c.AIOwnerWriteLimit,
		"AI_INVALID_LIMIT": &c.AIInvalidLimit,
	} {
		if value := os.Getenv(key); value != "" {
			n, err := strconv.Atoi(value)
			if err != nil || n < 1 || n > 1000000 {
				return Config{}, errors.New(key + " must be a positive request count up to 1000000")
			}
			*target = n
		}
	}
	if c.MySQLUser == "" || c.MySQLPassword == "" {
		return Config{}, errors.New("MYSQL_USER and MYSQL_PASSWORD are required; use -preview for UI only")
	}
	port, err := strconv.Atoi(c.MySQLPort)
	if err != nil || port < 1 || port > 65535 {
		return Config{}, errors.New("MYSQL_PORT must be between 1 and 65535")
	}
	if c.MySQLTLS != "true" && c.MySQLTLS != "false" {
		return Config{}, errors.New("MYSQL_TLS must be true or false")
	}
	ip := net.ParseIP(c.MySQLHost)
	if c.MySQLTLS == "false" && c.MySQLHost != "localhost" && (ip == nil || !ip.IsLoopback()) {
		return Config{}, errors.New("remote MySQL connections require MYSQL_TLS=true")
	}
	return c, nil
}

func (c Config) OIDCEnabled() bool {
	return c.OIDCIssuerURL != "" && c.OIDCClientID != "" && c.OIDCClientSecret != ""
}

func (c Config) FCMEnabled() bool {
	return c.FCMProjectID != "" && c.FCMClientEmail != "" && c.FCMPrivateKey != ""
}

func (c *Config) loadFCMCredentialsFile() error {
	raw, err := os.ReadFile(c.FCMCredentialsFile)
	if err != nil {
		return errors.New("cannot read FCM_CREDENTIALS_FILE; verify path and file permissions")
	}
	if len(raw) > 64*1024 {
		return errors.New("FCM_CREDENTIALS_FILE is unexpectedly large")
	}
	var sa struct {
		ProjectID   string `json:"project_id"`
		ClientEmail string `json:"client_email"`
		PrivateKey  string `json:"private_key"`
		TokenURI    string `json:"token_uri"`
	}
	if err := json.Unmarshal(raw, &sa); err != nil {
		return errors.New("FCM_CREDENTIALS_FILE is not valid JSON")
	}
	if c.FCMProjectID == "" {
		c.FCMProjectID = strings.TrimSpace(sa.ProjectID)
	}
	if c.FCMClientEmail == "" {
		c.FCMClientEmail = strings.TrimSpace(sa.ClientEmail)
	}
	if c.FCMPrivateKey == "" {
		c.FCMPrivateKey = strings.TrimSpace(sa.PrivateKey)
	}
	if os.Getenv("FCM_TOKEN_URL") == "" && strings.TrimSpace(sa.TokenURI) != "" {
		c.FCMTokenURL = strings.TrimSpace(sa.TokenURI)
	}
	return nil
}

func ParseRSAPrivateKeyPEM(pemText string) (*rsa.PrivateKey, error) {
	block, _ := pem.Decode([]byte(pemText))
	if block == nil {
		return nil, errors.New("invalid RSA private key PEM")
	}
	if key, err := x509.ParsePKCS8PrivateKey(block.Bytes); err == nil {
		rsaKey, ok := key.(*rsa.PrivateKey)
		if !ok {
			return nil, errors.New("FCM private key must be RSA")
		}
		return rsaKey, nil
	}
	return x509.ParsePKCS1PrivateKey(block.Bytes)
}

func validateServiceURL(raw, name string) error {
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return errors.New(name + " must be a clean URL without credentials, query, or fragment")
	}
	ip := net.ParseIP(u.Hostname())
	if u.Scheme != "https" && !(u.Scheme == "http" && (u.Hostname() == "localhost" || ip != nil && ip.IsLoopback())) {
		return errors.New(name + " requires HTTPS except on loopback")
	}
	return nil
}

func (c Config) validateFCM() error {
	configured := c.FCMCredentialsFile != "" || c.FCMProjectID != "" || c.FCMClientEmail != "" || c.FCMPrivateKey != ""
	if !configured {
		return nil
	}
	if !c.FCMEnabled() {
		return errors.New("FCM requires FCM_CREDENTIALS_FILE or all of FCM_PROJECT_ID, FCM_CLIENT_EMAIL, and FCM_PRIVATE_KEY")
	}
	if strings.ContainsAny(c.FCMProjectID+c.FCMClientEmail, "\r\n /\\?") {
		return errors.New("FCM_PROJECT_ID and FCM_CLIENT_EMAIL contain invalid characters")
	}
	if _, err := ParseRSAPrivateKeyPEM(c.FCMPrivateKey); err != nil {
		return errors.New("FCM_PRIVATE_KEY must be a valid PEM-encoded RSA private key")
	}
	tokenURL := c.FCMTokenURL
	if tokenURL == "" {
		tokenURL = "https://oauth2.googleapis.com/token"
	}
	if err := validateServiceURL(tokenURL, "FCM_TOKEN_URL"); err != nil {
		return err
	}
	apiBase := c.FCMAPIBaseURL
	if apiBase == "" {
		apiBase = "https://fcm.googleapis.com"
	}
	return validateServiceURL(apiBase, "FCM_API_BASE_URL")
}

func (c Config) validateOIDC() error {
	configured := c.OIDCIssuerURL != "" || c.OIDCClientID != "" || c.OIDCClientSecret != ""
	if !configured {
		return nil
	}
	if !c.OIDCEnabled() {
		return errors.New("OIDC_ISSUER_URL, OIDC_CLIENT_ID and OIDC_CLIENT_SECRET must all be configured")
	}
	u, err := url.Parse(c.OIDCIssuerURL)
	if err != nil || u.Host == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return errors.New("OIDC_ISSUER_URL must be an issuer URL without credentials, query or fragment")
	}
	ip := net.ParseIP(u.Hostname())
	if u.Scheme != "https" && !(u.Scheme == "http" && (u.Hostname() == "localhost" || ip != nil && ip.IsLoopback())) {
		return errors.New("OIDC_ISSUER_URL requires HTTPS except on loopback")
	}
	if strings.TrimSpace(c.OIDCClientID) == "" || strings.TrimSpace(c.OIDCClientSecret) == "" ||
		strings.ContainsAny(c.OIDCClientID+c.OIDCClientSecret, "\r\n") {
		return errors.New("OIDC client credentials must be non-empty and contain no line breaks")
	}
	name := strings.TrimSpace(c.OIDCProviderName)
	if name == "" || len(name) > 80 || strings.IndexFunc(name, func(r rune) bool { return r < 0x20 || r == 0x7f }) >= 0 {
		return errors.New("OIDC_PROVIDER_NAME must be 1..80 printable characters")
	}
	return nil
}

func (c Config) validateAssistant() error {
	if c.AssistantAPIKey == "" && c.AssistantModel == "" {
		return nil
	}
	if strings.TrimSpace(c.AssistantAPIKey) == "" || strings.ContainsAny(c.AssistantAPIKey, "\r\n") || strings.TrimSpace(c.AssistantModel) == "" {
		return errors.New("AI_API_KEY and AI_MODEL must both be configured")
	}
	u, err := url.Parse(c.AssistantBaseURL)
	if err != nil || u.Host == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return errors.New("AI_BASE_URL must be an API base URL without credentials or query")
	}
	ip := net.ParseIP(u.Hostname())
	if u.Scheme != "https" && !(u.Scheme == "http" && (u.Hostname() == "localhost" || ip != nil && ip.IsLoopback())) {
		return errors.New("AI_BASE_URL requires HTTPS except on loopback")
	}
	if c.AssistantTimeoutSeconds < 1 || c.AssistantTimeoutSeconds > 60 || c.AssistantRateLimit < 1 || c.AssistantRateLimit > 120 {
		return errors.New("AI_TIMEOUT_SECONDS must be 1..60 and AI_CHAT_RATE_LIMIT must be 1..120")
	}
	return nil
}

func value(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

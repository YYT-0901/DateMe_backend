package config

import (
	"errors"
	"net"
	"net/mail"
	"net/url"
	"os"
	"strconv"
	"strings"
)

type Config struct {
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
}

// ValidateApp is separate from connection validation so explicit migrations do
// not require an SMTP transport or session/verification secret.
func (c Config) ValidateApp() error {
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
	ip := net.ParseIP(u.Hostname())
	local := u.Hostname() == "localhost" || ip != nil && ip.IsLoopback()
	if u.Scheme != "https" && !(u.Scheme == "http" && local) {
		return errors.New("remote PUBLIC_URL requires HTTPS")
	}
	if !local && !c.CookieSecure {
		return errors.New("remote PUBLIC_URL requires COOKIE_SECURE=true")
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
		HTTPAddr:             value("HTTP_ADDR", "127.0.0.1:8080"),
		MySQLHost:            value("MYSQL_HOST", "127.0.0.1"),
		MySQLPort:            value("MYSQL_PORT", "3306"),
		MySQLDatabase:        value("MYSQL_DATABASE", "dateme"),
		MySQLUser:            os.Getenv("MYSQL_USER"),
		MySQLPassword:        os.Getenv("MYSQL_PASSWORD"),
		MySQLTLS:             value("MYSQL_TLS", "false"),
		AppSecret:            os.Getenv("APP_SECRET"),
		PublicURL:            value("PUBLIC_URL", "http://127.0.0.1:8080"),
		SMTPHost:             value("SMTP_HOST", "127.0.0.1"),
		SMTPPort:             value("SMTP_PORT", "1025"),
		SMTPFrom:             value("SMTP_FROM", "noreply@dateme.local"),
		SMTPUser:             os.Getenv("SMTP_USER"),
		SMTPPassword:         os.Getenv("SMTP_PASSWORD"),
		SMTPTLS:              value("SMTP_TLS", "none"),
		CookieSecure:         value("COOKIE_SECURE", "false") == "true",
		AITokenSecret:        os.Getenv("AI_TOKEN_SECRET"),
		AITrustLoopbackProxy: os.Getenv("AI_TRUST_LOOPBACK_PROXY") == "true",
		AITrustNgrokProxy:    os.Getenv("AI_TRUST_NGROK_PROXY") == "true",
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

func value(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

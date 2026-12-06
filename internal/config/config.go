package config

import (
	"encoding/base64"
	"errors"
	"net"
	"net/url"
	"os"
	"strings"
)

type Config struct {
	GearManagerDir             string
	TOTPEncryptionKeysPrevious [][]byte
	TOTPEncryptionKey          []byte
	PrivacyContactName         string
	PrivacyContactAddress      string
	Port                       string
	ListenAddr                 string
	DatabaseURL                string
	Env                        string
	CookieSecure               bool
	TrustProxyHeaders          bool
	PublicOrigin               string
	AdminUsername              string
	AdminPassword              string
	RisingGodsProxyURL         string
	RisingGodsProxyToken       string
	// VAPIDPrivateKey and VAPIDSubject switch Web Push on (FR-32, SC-054).
	VAPIDPrivateKey string
	VAPIDSubject    string
	DiscordBotToken string
	DiscordApplicationID string
	DiscordGuildID string
	DiscordPublicKey string
}

func Load() (*Config, error) {
	env := getEnv("ENV", "development")
	port := getEnv("PORT", "8080")
	listenAddr := getEnv("LISTEN_ADDR", "")
	if listenAddr == "" {
		if env == "production" {
			listenAddr = "127.0.0.1:" + port
		} else {
			listenAddr = ":" + port
		}
	}
	c := &Config{
		GearManagerDir:        strings.TrimSpace(os.Getenv("GEAR_MANAGER_DIR")),
		PrivacyContactName:    strings.TrimSpace(os.Getenv("PRIVACY_CONTACT_NAME")),
		PrivacyContactAddress: strings.TrimSpace(os.Getenv("PRIVACY_CONTACT_ADDRESS")),
		Port:                  port,
		ListenAddr:            listenAddr,
		DatabaseURL:           getEnv("DATABASE_URL", "file:raid.db?_pragma=journal_mode(WAL)"),
		Env:                   env,
		CookieSecure:          getEnv("COOKIE_SECURE", "") == "true" || env == "production",
		TrustProxyHeaders:     getEnv("TRUST_PROXY_HEADERS", "") == "true",
		PublicOrigin:          strings.TrimSpace(getEnv("PUBLIC_ORIGIN", "")),
		AdminUsername:         getEnv("ADMIN_USERNAME", "Robin"),
		AdminPassword:         getEnv("ADMIN_PASSWORD", "development-password"),
		RisingGodsProxyURL:    strings.TrimRight(strings.TrimSpace(getEnv("RISING_GODS_PROXY_URL", "")), "/"),
		RisingGodsProxyToken:  strings.TrimSpace(getEnv("RISING_GODS_PROXY_TOKEN", "")),
		VAPIDPrivateKey:       strings.TrimSpace(getEnv("VAPID_PRIVATE_KEY", "")),
		VAPIDSubject:          strings.TrimSpace(getEnv("VAPID_SUBJECT", "")),
		DiscordBotToken:       strings.TrimSpace(getEnv("DISCORD_BOT_TOKEN", "")),
		DiscordApplicationID:  strings.TrimSpace(getEnv("DISCORD_APPLICATION_ID", "")),
		DiscordGuildID:        strings.TrimSpace(getEnv("DISCORD_GUILD_ID", "")),
		DiscordPublicKey:      strings.TrimSpace(getEnv("DISCORD_PUBLIC_KEY", "")),
	}
	if raw := strings.TrimSpace(os.Getenv("TOTP_ENCRYPTION_KEY")); raw != "" {
		key, err := base64.StdEncoding.DecodeString(raw)
		if err != nil || len(key) != 32 {
			return nil, errors.New("TOTP_ENCRYPTION_KEY must be base64 encoding of 32 bytes")
		}
		c.TOTPEncryptionKey = key
	}
	if raw := strings.TrimSpace(os.Getenv("TOTP_ENCRYPTION_KEYS_PREVIOUS")); raw != "" {
		if len(c.TOTPEncryptionKey) == 0 {
			return nil, errors.New("previous TOTP keys require a current key")
		}
		for _, encoded := range strings.Split(raw, ",") {
			key, err := base64.StdEncoding.DecodeString(strings.TrimSpace(encoded))
			if err != nil || len(key) != 32 {
				return nil, errors.New("TOTP_ENCRYPTION_KEYS_PREVIOUS must contain comma-separated base64 32-byte keys")
			}
			c.TOTPEncryptionKeysPrevious = append(c.TOTPEncryptionKeysPrevious, key)
		}
	}
	if (c.VAPIDPrivateKey == "") != (c.VAPIDSubject == "") {
		return nil, errors.New("VAPID_PRIVATE_KEY and VAPID_SUBJECT must be set together")
	}
	if (c.RisingGodsProxyURL == "") != (c.RisingGodsProxyToken == "") {
		return nil, errors.New("RISING_GODS_PROXY_URL and RISING_GODS_PROXY_TOKEN must be set together")
	}
	if c.RisingGodsProxyURL != "" {
		u, err := url.Parse(c.RisingGodsProxyURL)
		if err != nil || u.Scheme != "https" || u.Host == "" || u.Path != "" {
			return nil, errors.New("RISING_GODS_PROXY_URL must be an https origin without a path")
		}
	}
	if c.PublicOrigin != "" || env == "production" {
		if err := validatePublicOrigin(c.PublicOrigin, env == "production"); err != nil {
			return nil, err
		}
	}
	if env == "production" {
		if c.PrivacyContactName == "" || c.PrivacyContactAddress == "" {
			return nil, errors.New("production requires PRIVACY_CONTACT_NAME and PRIVACY_CONTACT_ADDRESS")
		}
		username := strings.TrimSpace(os.Getenv("ADMIN_USERNAME"))
		password := os.Getenv("ADMIN_PASSWORD")
		if username == "" || strings.EqualFold(username, "Robin") || strings.TrimSpace(password) == "" || password == "test" || password == "development-password" {
			return nil, errors.New("production requires explicit nondefault ADMIN_USERNAME and ADMIN_PASSWORD")
		}
		host, _, err := net.SplitHostPort(c.ListenAddr)
		if err != nil || host == "" {
			return nil, errors.New("LISTEN_ADDR must be a host:port address")
		}
		ip := net.ParseIP(host)
		if (ip != nil && !ip.IsLoopback()) || (ip == nil && !strings.EqualFold(host, "localhost")) {
			return nil, errors.New("production LISTEN_ADDR must use a loopback host")
		}
	}
	return c, nil
}

// validatePublicOrigin checks PUBLIC_ORIGIN, the only source of the WebAuthn
// relying party (SC-007). Production needs an HTTPS origin without a path.
func validatePublicOrigin(origin string, isProduction bool) error {
	if origin == "" {
		return errors.New("production requires PUBLIC_ORIGIN, the HTTPS origin of the site")
	}
	u, err := url.Parse(origin)
	if err != nil || u.Host == "" || u.Hostname() == "" || u.User != nil ||
		(u.Path != "" && u.Path != "/") || u.RawQuery != "" || u.Fragment != "" {
		return errors.New("PUBLIC_ORIGIN must be an origin such as https://example.org")
	}
	if u.Scheme != "https" && (isProduction || u.Scheme != "http") {
		return errors.New("PUBLIC_ORIGIN must use https in production")
	}
	return nil
}

func getEnv(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}

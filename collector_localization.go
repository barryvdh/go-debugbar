package debugbar

import (
	"os"
	"sync"
)

// LocalizationCollector collects the locale and translation domain in use.
type LocalizationCollector struct {
	mu     sync.Mutex
	locale string
	domain string
}

// NewLocalizationCollector creates a localization collector.
func NewLocalizationCollector(locale, domain string) *LocalizationCollector {
	return &LocalizationCollector{locale: locale, domain: domain}
}

// NewLocalizationCollectorFromEnv reads the locale from LC_ALL, LC_MESSAGES
// or LANG and the domain from TEXTDOMAIN.
func NewLocalizationCollectorFromEnv() *LocalizationCollector {
	locale := "C"
	for _, key := range []string{"LC_ALL", "LC_MESSAGES", "LANG"} {
		if value := os.Getenv(key); value != "" {
			locale = value
			break
		}
	}
	domain, ok := os.LookupEnv("TEXTDOMAIN")
	if !ok {
		domain = "messages"
	}
	return NewLocalizationCollector(locale, domain)
}

// SetLocale sets the locale.
func (c *LocalizationCollector) SetLocale(locale string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.locale = locale
}

// SetDomain sets the translation domain.
func (c *LocalizationCollector) SetDomain(domain string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.domain = domain
}

// Name implements [DataCollector].
func (c *LocalizationCollector) Name() string {
	return "localization"
}

// Collect implements [DataCollector].
func (c *LocalizationCollector) Collect() any {
	c.mu.Lock()
	defer c.mu.Unlock()
	return Object{
		{Key: "locale", Value: c.locale},
		{Key: "domain", Value: c.domain},
	}
}

// Widgets implements [Renderable].
func (c *LocalizationCollector) Widgets() []Widget {
	return []Widget{
		{Name: "domain", Options: Object{
			{Key: "icon", Value: "bookmark"},
			{Key: "map", Value: "localization.domain"},
		}},
		{Name: "locale", Options: Object{
			{Key: "icon", Value: "flag"},
			{Key: "map", Value: "localization.locale"},
		}},
	}
}

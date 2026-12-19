// @file logsecrets.go
// @description The literal secrets the log masks (the settings' keys and passwords, the indexers' keys), read at most
// once a minute so a busy log does not open every sealed key for every line, and read again at once when a secret
// setting changes.
// Used by: server.Setup (logbook.Default().SetSecrets).
package server

import (
	"sync"
	"time"

	"reel/internal/logbook"
	"reel/internal/settings"
)

type secretCache struct {
	read func() []string
	mu   sync.Mutex
	at   time.Time
	keep []string
}

func (c *secretCache) get() []string {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.at.IsZero() || time.Since(c.at) > time.Minute {
		c.keep, c.at = c.read(), time.Now()
	}
	return c.keep
}

func (c *secretCache) reset() {
	c.mu.Lock()
	c.at = time.Time{}
	c.mu.Unlock()
}

// maskSecretsInLog hands the log its source of literal secrets.
func maskSecretsInLog(svc *settings.Service, indexerKeys func() []string) {
	c := &secretCache{read: func() []string { return append(svc.SecretValues(), indexerKeys()...) }}
	svc.OnUpdate(func(_ string, keys []string) {
		for _, k := range keys {
			if settings.IsSecret(k) {
				c.reset()
				return
			}
		}
	})
	logbook.Default().SetSecrets("reel", c.get)
}

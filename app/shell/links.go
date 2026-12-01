package shell

import (
	"context"

	"github.com/liamg/oriel/registry"
)

// links opens the links in the window's text with system.open, so a plugin's hook on it sees each.
type links struct{ sh *shell }

func (l links) OpenLink(url string) {
	if err := l.sh.cfg.Registry.Run(context.Background(), "system.open", registry.Args{"url": url}); err != nil {
		l.sh.cfg.Logs.Logger("shell").Warn("open link", "url", url, "err", err)
	}
}

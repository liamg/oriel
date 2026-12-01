package kit

import (
	"slices"

	"github.com/liamg/oriel/plugin"
	"github.com/liamg/oriel/registry"
)

// HomePinnedOption is the Home sections pinned as tabs of their own, by name, in their tabs' order.
const HomePinnedOption = "home.pinned"

// HomePinned are the sections pinned as tabs.
func HomePinned(h plugin.Host) []string {
	v, _ := registry.Option[[]string](h.Options(), HomePinnedOption, registry.At{})
	return v
}

// HomeSectionPinned says Home's section name is pinned as a tab.
func HomeSectionPinned(h plugin.Host, name string) bool { return slices.Contains(HomePinned(h), name) }

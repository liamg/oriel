package prui

import (
	"regexp"
	"strings"

	"github.com/liamg/oriel/ui"
	"github.com/liamg/oriel/ui/widget"
)

// badgeImage is a shields.io badge in markdown, as a comment a review posts opens with: its alt text says its kind and
// severity ("security: critical").
var badgeImage = regexp.MustCompile(`!\[([^\]]*)\]\(https://img\.shields\.io/[^)\s]*\)`)

// Badges are the badges heading a comment, by their alt text, and its words after them.
func Badges(body string) (badges []string, words string) {
	lines := strings.Split(body, "\n")
	i := 0
	for ; i < len(lines); i++ {
		l := strings.TrimSpace(lines[i])
		if l == "" {
			continue
		}
		ms := badgeImage.FindAllStringSubmatch(l, -1)
		if len(ms) == 0 || strings.TrimSpace(badgeImage.ReplaceAllString(l, "")) != "" {
			break
		}
		for _, m := range ms {
			badges = append(badges, m[1])
		}
	}
	return badges, strings.TrimSpace(strings.Join(lines[i:], "\n"))
}

// BadgeChip is a comment's badge where it's shown in a line: a chip of its kind and severity, in the severity's tone.
func BadgeChip(c *ui.Ctx, key any, badge, help string) {
	cat, sev, ok := strings.Cut(badge, ": ")
	if !ok {
		cat, sev = "", badge
	}
	widget.Chip(c, key, strings.ToUpper(FindingShort(cat, sev)), SeverityTone(c.Theme(), sev), help)
}

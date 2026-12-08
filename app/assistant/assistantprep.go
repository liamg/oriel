package assistant

import (
	"fmt"
	"slices"
	"time"

	"github.com/liamg/oriel/conversation"
	"github.com/liamg/oriel/registry"
)

// Review prep: a review newly asked of the user gets a read from Ori, made with the code tools and links: what the
// pull request changes, why, where to look first, and anything that looks off. At most prepsADay; the rest on demand.

const (
	prepsADay  = 5
	prepRecent = 24 * time.Hour // requests older than this when first seen aren't prepped
)

const momentPrep momentKind = "review prep"

// prepReviews raises a prep for each request asked of the user that hasn't had one.
func (x *Assistant) prepReviews(asked []registry.ReviewRequest) {
	if !x.remarking() || !x.bool("assistant.prep") {
		return
	}
	now := x.h.Clock().Now()
	day := now.Format(time.DateOnly)
	if x.brief.PrepDay != day {
		x.brief.PrepDay, x.brief.Preps = day, 0
	}
	dirty := false
	defer func() {
		if dirty {
			x.saveBrief()
		}
	}()
	for _, r := range asked {
		at := r.Asked
		if r.URL == "" || slices.Contains(x.brief.Prepped, r.URL) || (!at.IsZero() && now.Sub(at) > prepRecent) {
			continue
		}
		x.brief.Prepped = append(x.brief.Prepped, r.URL)
		if over := len(x.brief.Prepped) - maxMoments; over > 0 {
			x.brief.Prepped = x.brief.Prepped[over:]
		}
		dirty = true
		if x.brief.Preps >= prepsADay {
			continue
		}
		x.brief.Preps++
		text := fmt.Sprintf("%s#%d %s, by %s, asks for the user's review. Prepare a read with code_read, links and the ticket or plan it names: "+
			"what it changes, why, where to look first, and anything that looks off. Keep it to four short lines.", r.Repo, r.Number, clipLine(r.Title, 80), r.Author)
		x.add(moment{Kind: momentPrep, Name: fmt.Sprintf("#%d", r.Number), Text: text, URL: r.URL, Notable: true, Key: r.URL,
			Offers: []conversation.Item{{Title: fmt.Sprintf("Review #%d", r.Number), URL: r.URL}}})
	}
}

package agentui

import "github.com/liamg/oriel/core"

// Conversation blocks' kinds.
const (
	convoAnchor = iota
	convoComment
	convoWorking
	convoFeet
	convoStarting
	convoFailure
)

// convoBlock is a block of a request's conversation: its key, its kind, and its comment's index.
type convoBlock struct {
	key      string
	kind, at int
}

// commentFacts is what a comment's body links to, read from it once.
type commentFacts struct {
	files  []core.LocalFile
	images []string
}

// convoKey is what a conversation's blocks are laid out from: a thread's comments changed are a new slice.
type convoKey struct {
	thread       core.ThreadID
	comments     *core.Comment
	n            int
	anchor, busy bool
	starting     bool
	failed       bool
}

// convoBlocks are a request's conversation as last laid out, with each comment's facts and the agent's last word.
type convoBlocks struct {
	made      bool
	key       convoKey
	blocks    []convoBlock
	facts     []commentFacts
	bodies    []string // the bodies facts were read from, so an unchanged comment keeps its own
	lastAgent string
}

// of lays out t's conversation again only when its comments, anchor, busyness or the agent's starting or failing changed.
func (l *convoBlocks) of(t core.Thread, starting, failed bool) *convoBlocks {
	k := convoKey{thread: t.ID, n: len(t.Comments), anchor: t.Anchor != nil, busy: t.Busy, starting: starting, failed: failed}
	if k.n > 0 {
		k.comments = &t.Comments[0]
	}
	if l.made && l.key == k {
		return l
	}
	bs := make([]convoBlock, 0, len(t.Comments)+4)
	if k.anchor {
		bs = append(bs, convoBlock{key: "\x00anchor", kind: convoAnchor})
	}
	facts, bodies := make([]commentFacts, len(t.Comments)), make([]string, len(t.Comments))
	for i, cm := range t.Comments {
		bs = append(bs, convoBlock{key: cm.ID, kind: convoComment, at: i})
		bodies[i] = cm.Body
		if l.key.thread == t.ID && i < len(l.facts) && l.bodies[i] == cm.Body {
			facts[i] = l.facts[i]
		} else {
			facts[i] = commentFacts{files: core.LocalFiles(cm.Body), images: core.LocalImages(cm.Body)}
		}
	}
	if k.busy {
		bs = append(bs, convoBlock{key: "\x00working", kind: convoWorking})
	}
	bs = append(bs, convoBlock{key: "\x00feet", kind: convoFeet})
	if starting {
		bs = append(bs, convoBlock{key: "\x00starting", kind: convoStarting})
	}
	if failed {
		bs = append(bs, convoBlock{key: "\x00failure", kind: convoFailure})
	}
	*l = convoBlocks{made: true, key: k, blocks: bs, facts: facts, bodies: bodies, lastAgent: lastAgentComment(t)}
	return l
}

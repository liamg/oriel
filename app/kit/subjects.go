package kit

// SessionSubject is what a session's row stands for: "session:" then its id.
const SessionSubject = "session:"

// PathSubject is what a file's or folder's row stands for: "path:" then its absolute path, a folder's ending in the
// path separator.
const PathSubject = "path:"

// HomeSectionSubject is what a Home section's row in Home's column stands for: "home.section:" then its name.
const HomeSectionSubject = "home.section:"

// HomePinnedSubject is what a Home section's tab stands for, once it's pinned: "home.pinned:" then its name.
const HomePinnedSubject = "home.pinned:"

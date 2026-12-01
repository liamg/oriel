---
id: shell/links
covers: [ui.link_preview, link-preview]
related: [agent/requests, agent/reviews, plugins/lua]
---

# Links

A link in text (a request, a comment, a pull request's description, the Brief) opens in your browser on a click, or
`⏎` with it focused.

## Where a link leads {#preview}

Rest the pointer on a link for a moment and a card shows where it leads, without leaving what you're reading:

- **A pull request** on a code host Oriel knows: the host, its number, whether it's open, merged or closed, who wrote
  it, its title, its size and its branches.
- **A web page**: its site, title and description, and the picture it offers for sharing (its `og:image`).
- **A picture**: the picture.
- Anything else: the address.

While it's being looked up the card says so. What a link leads to is looked up once and kept while Oriel runs. The
card goes when the pointer leaves the link and the card.

Looking up a page means fetching it, so resting on a link contacts its site. Oriel asks for the page's head and the
picture alone, with no cookies and a user agent that names no one, and gives up on anything slow or large.
`ui.link_preview` says which links it fetches:

| Value | Fetches |
|---|---|
| `public` (the default) | pages on the internet, directly; never one on this machine or a private network, so a link in somebody else's text can't reach into yours |
| `all` | those too, through the proxy the environment names: your intranet's pages |
| `off` | nothing: the card shows only the address, and no pull request is looked up either |

A plugin can say what its own links lead to with `oriel.link.preview` ([Lua](plugins/lua)).

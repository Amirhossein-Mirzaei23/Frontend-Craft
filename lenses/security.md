# The `security` lens

**Severity ceiling:** Critical

**Covers:** v-html/dangerouslySetInnerHTML, client-exposed secrets, NEXT_PUBLIC_, open redirects, postMessage, unsafe URL construction, SSR data leakage.

The security lens looks at the boundary between what the browser can see and
what it must not.

## What to check

- **Raw HTML.** `v-html`, `dangerouslySetInnerHTML` and `innerHTML` put
  content into the DOM without escaping it. The content is either
  developer-authored (then it is a smell, because the framework has an
  escape hatch) or user-authored (then it is an XSS hole). Never both.
- **Client-exposed secrets.** Anything in the client bundle is public. A
  secret in a `NEXT_PUBLIC_` variable, in a `VITE_` variable, in a config
  the client imports, or in a component's props, is a secret that leaked.
  The rule is simple: a secret never reaches the browser, and the browser
  never holds one.
- **Open redirects.** A redirect whose target comes from the query string
  sends the user wherever the sender says. The target has to be checked
  against an allowlist, or restricted to a relative path.
- **`postMessage`.** A message handler that trusts its origin, or that acts
  on the message without checking what it received, is a hole in the frame
  boundary. The origin check is not optional.
- **Unsafe URL construction.** A URL built by concatenating a user value
  into a scheme is a `javascript:` URL waiting to happen. A URL that goes
  into `href` or `src` has to be built from parts that cannot change the
  scheme.
- **SSR data leakage.** Data fetched on the server and passed to the client
  crosses the boundary with everything in it: the whole user record, the
  internal flags, the fields the UI does not show. Send the fields the UI
  needs, not the record the server has.

## What a finding looks like

A finding here is unescaped content, a secret that reached the bundle, a
redirect the sender controls, a message handler that trusts the wrong
origin, a URL whose scheme is not fixed, or a server payload that carries
more than the page needs.

## How to record it

```
frontend-craft review record --lenses security \
  --finding '{"id":"F-7","lens":"security","severity":"critical","status":"confirmed","title":"the redirect target comes straight from the query string","path":"app/api/redirect/route.ts"}'
```

## The stack addendum

The pack's `lenses.md` says what this lens means for the stack: the Next.js
server action boundary and the `NEXT_PUBLIC_` rule, the Nuxt `server/` route
boundary and the `useState` payload, the Angular interceptor and the guard.

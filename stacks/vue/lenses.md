# Vue lens addendum

- Check `ref` versus `reactive` semantics and template unwrapping at component boundaries.
- Require stable `v-for` keys and preserve component identity when lists reorder.
- Prefer `computed` for derived state; scrutinise `watch` for avoidable effects, loops, and cleanup gaps.
- Verify `defineProps` defaults and emitted event contracts, including undefined and empty states.
- Treat `v-html` as an explicit security review point and sanitise untrusted HTML before rendering.

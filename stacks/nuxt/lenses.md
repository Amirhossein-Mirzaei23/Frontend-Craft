# Nuxt lens addendum

- Check hydration boundaries: browser-only APIs, time/random values, and locale-sensitive rendering must not diverge between SSR and CSR.
- Verify `useAsyncData` and `useFetch` keys, payload reuse, and error handling; avoid duplicate requests caused by unstable keys.
- Check auto-import names for collisions and keep composables explicit when the implicit import hides ownership.
- Treat `server/` routes and Nitro runtime-only APIs as server boundaries; never leak secrets into payloads.
- Verify `useState` values are serialisable and safe to share across SSR requests.

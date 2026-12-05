# Next.js lens addendum

- Check React Server Component and Client Component boundaries; keep `use client` as narrow as possible.
- Treat Server Actions as a mutation and authorization boundary; authenticate inside the action.
- Check serialisable props crossing the server/client boundary and stable metadata API usage.
- Prefer the current `proxy.ts` convention over deprecated middleware patterns where the target version requires it.
- Verify `next/image` sizing, remote image policy, and route-level loading and error boundaries.

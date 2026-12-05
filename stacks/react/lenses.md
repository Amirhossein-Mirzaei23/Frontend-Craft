# React lens addendum

- Check `useEffect` dependencies, stale closures, cleanup, and whether the effect should be derived during render instead.
- Require stable list keys tied to item identity, not array position.
- Treat `useMemo` and `useCallback` as measured tools; avoid memoisation that obscures simpler state flow.
- Check context value identity and provider breadth for unnecessary render fan-out.
- Keep state close to its owner unless sharing is an explicit contract.

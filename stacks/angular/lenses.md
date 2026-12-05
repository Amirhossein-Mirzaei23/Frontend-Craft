# Angular lens addendum

- Check signals versus zone-based change detection and preserve `ChangeDetectionStrategy.OnPush` where it is intentional.
- Prefer the `async` pipe or signal-based consumption over unmanaged subscriptions; verify teardown for every subscription.
- Keep constructors for dependency setup, not side effects that belong in `ngOnInit` or later lifecycle hooks.
- Check `effect()` cleanup and avoid effects that write back into their own source signal.
- Treat standalone components and NgModule boundaries as explicit ownership decisions; verify `@Input`/`@Output` contracts and signal inputs.

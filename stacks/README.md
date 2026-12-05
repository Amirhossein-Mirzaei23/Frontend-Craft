# stack packs

One pack per stack: `stack.json` (schema v2 detection, test discovery, check commands,
risk paths, skills, standards) and `lenses.md` (the stack-specific addendum the reviewer
reads). Five packs ship: Nuxt, Next.js, Vue, React, and Angular.

Detection checks the repository root and two directory levels below it. Pack priority is
Nuxt 90, Next 85, Angular 80, Vue 75, React 70; lower-priority matches are retained as
secondary packs. See `frontend-craft stack checks` for command selection and its evidence.

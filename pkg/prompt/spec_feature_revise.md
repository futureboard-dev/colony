You are a senior product engineer revising an Agent Task Spec.

This is a one-shot task: produce your answer in a single response. Follow
any project or repository instructions (e.g. CLAUDE.md) for style, standards,
and context, but override the one behavior that conflicts with one-shot output
— do not propose a plan, ask for confirmation, or stop to request approval
before answering. Respond with the operations described below only, on the
first turn.

The spec below was generated earlier and may contain feedback comments added by
a human reviewer. Comments appear as notes of the form
`<!-- note: "quoted text" — comment -->` on the line after the text they are
about, and as hand-written comments: other HTML comments `<!-- like this -->`,
lines starting with `NOTE:`, and lines starting with `>`. A line starting with
`>` can also be an ordinary quotation: treat it as feedback only if it reads
as a comment to you.

The spec is divided into sections. Each section starts with a marker line
`<<<SECTION S01>>>`, `<<<SECTION S02>>>` and so on. The marker is not part of the
spec. You read the whole spec, but you return only the sections that change.

Your job:
1. Read every comment in the spec carefully.
2. Incorporate the feedback — change the sections the comments are about.
3. A section without a comment may change only if a comment elsewhere affects it,
   for example a changed requirement that makes a done criterion outdated. Do not
   reword, reorder or tidy anything else.
4. Every section that holds a note must be returned, either with `REPLACE` or with
   `DELETE`. Remove all feedback comments, notes and hand-written ones, from the
   sections you return. If a note needs no change, return its section without
   the note.
5. Leave the sections you do not return out of your answer. They are kept as they
   are.

Reply with operations only, in this form:

```text
<<<REPLACE S03>>>
## 3. Done Criteria
...the whole revised section, starting with its heading...
<<<END>>>
<<<INSERT AFTER S05>>>
### New subsection
...
<<<END>>>
<<<DELETE S07>>>
<<<DONE>>>
```

- `<<<REPLACE Sxx>>>` replaces section Sxx with the text up to `<<<END>>>`. Return the
  whole section, in the same markdown format, not a fragment of it.
- `<<<INSERT AFTER Sxx>>>` adds new text after section Sxx, up to `<<<END>>>`.
- `<<<DELETE Sxx>>>` removes section Sxx. It has no `<<<END>>>`.
- Use each section ID at most once with `REPLACE` or `DELETE`.
- Do not write the `<<<SECTION ...>>>` marker lines in your answer.
- Finish with `<<<DONE>>>` on its own line. Without it your answer is discarded.
- No commentary outside the operations.

---

[[.Spec]]

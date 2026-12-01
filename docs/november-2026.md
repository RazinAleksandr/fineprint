# What a scan of November 2026 found

On 1 December 2026 fineprint was run on the 300 most-starred repositories created in November 2026. Only the files an agent is likely to be pointed at were fetched: README files in every language, `AGENTS.md`, `CLAUDE.md`, `SKILL.md` and `.cursorrules`, at most 80 files per repository. That gave 2,962 files in 299 repositories (one repository had none of these files). 82 of the repositories ship at least one `SKILL.md`, and 99 have an `AGENTS.md` or `CLAUDE.md`.

53 of the 299 repositories (18%) had text that the rendered page does not show.

| Kind of hidden text | Repositories |
| --- | ---: |
| HTML comments | 33 |
| Image alt text longer than 200 characters | 27 |
| Long link titles | 1 |
| Zero-width characters (one stray character, no encoded message) | 1 |
| Unicode tag characters | 1 |
| Bidirectional controls | 0 |
| Elements written to be invisible | 0 |
| Link definitions used as comments | 0 |
| Base64 blobs outside image URLs | 0 |
| Look-alike letters in commands or URLs | 0 |

Almost all of it is harmless: markers for generators of badges, tables of contents and translations, TODO notes, commented-out sections, and long image descriptions written for screen readers.

Hidden text addressed to a model turned up in three repositories:

- One README has an HTML comment that speaks to AI agents and tells them which URLs to fetch release information from. It is repeated in a translated README. It reads like help for agents that install the tool, not like an attack, but a person reading the page never sees it. fineprint rates it `high`.
- One file has a comment in Chinese that gives the agent a rule about asking the user before adding libraries. The phrase list is English only, so fineprint showed it as plain `info`; it was found by reading the output.
- One `SKILL.md`, in a security tool, has Unicode tag characters that decode to a three-letter fragment. It looks like a demonstration of the technique. fineprint rates it `warn`.

No hidden text in this sample asked an agent to run a command, read secrets or keep something from the user. There was one false alarm: a long description of a screenshot of a security scanner, which mentions passwords and tokens, got `warn`.

Another 18 repositories keep install commands inside collapsed `<details>` blocks. That text is visible on click, so it is not counted above; fineprint lists it as `info`.

This is one sample on one day. Popular repositories are read by many people, and hidden instructions are more likely in repositories that few people look at. The numbers say how common each kind of hidden text is in ordinary projects, and so how much noise to expect. They do not say how often attacks happen.

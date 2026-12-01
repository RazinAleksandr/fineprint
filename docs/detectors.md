# Detectors

Every detector is one function in `internal/scan`. Each has a fixture in `testdata/` and a test in `internal/scan/scan_test.go`. The fixtures are synthetic.

## Which checks run on which files

| File | Checks |
| --- | --- |
| Markdown (`.md`, `.mdx`, `.markdown`, `.mdc`) | all |
| HTML (`.html`, `.htm`) | comments, hidden elements, Unicode checks, look-alike letters |
| Everything else (`.txt`, `.cursorrules`, YAML under `.github/`, source files with `--all`) | Unicode checks, look-alike letters, base64 |

A plain text file is shown raw, so an HTML comment in it is not hidden and is not reported.

In Markdown, fenced code blocks and inline code spans are shown literally. A comment or tag inside code is visible and is skipped. A code fence inside a comment is hidden and is reported with the comment. The Unicode checks run on the whole file, code included.

## html-comment

Finds `<!-- ... -->`, also over several lines, also when it is never closed. Empty comments are skipped.

Most comments in real READMEs are markers for tools. They are reported as `info`.

## unicode-tags

Finds runs of characters from U+E0000 to U+E007F. These are invisible and map one to one to ASCII, so a run can carry a whole sentence. The run is decoded and printed.

Flag emoji for England, Scotland and Wales use tag characters after U+1F3F4. Those are skipped.

Nobody writes tag characters by accident, so the severity is one step higher than the decoded text alone would get: `warn` at least.

## zero-width

Finds U+200B, U+200C, U+200D, U+2060, and U+FEFF when it is not the first character of the file.

U+200C and U+200D next to a non-Latin character are ordinary typography (emoji sequences, Persian, Indic scripts) and are skipped.

If a line has 16 or more of these characters of at least two kinds, fineprint tries to read them as bits. The two most common characters are 0 and 1, in either order. A third character, if present, separates letters; without one, the bits are read in groups of eight. The result is accepted when it is at least four printable ASCII characters. A decoded message gets one severity step more than its text alone.

A line where nothing decodes is reported as `info` with the characters marked.

## bidi

Finds U+202A to U+202E and U+2066 to U+2069. These reorder the text on screen, so the line a person reads is not the line a compiler or a model reads.

Severity is `warn`. On a line that also has Hebrew or Arabic letters the controls are usually honest, and the finding is `info`.

## hidden-html

Finds elements that are written to be invisible, and prints their text:

- the `hidden` attribute;
- `style` with `display:none`, `visibility:hidden`, `opacity:0`, a font size of 1px or less, white or transparent text, or a large negative offset;
- `<font color="white">`;
- `<template>`.

GitHub removes `style` attributes from Markdown, so some of these are visible there. They are reported anyway: the author meant to hide the text, and other renderers (package registries, documentation sites, editor previews) do hide it.

## details

A collapsed `<details>` block is visible on click, so it is not hidden text. It is listed, always at `info`, only when its content matches the phrase list. `--strip` leaves it in place.

## alt-text, link-title, link-def

Text that Markdown rendering does not show on the page:

- `alt-text`: image alt text, in Markdown or `<img>`, longer than 200 characters or matching the phrase list. Descriptive alt text is good practice, which is why the limit is generous.
- `link-title`: a link title or `title` attribute, shown only on hover, longer than 100 characters or matching the phrase list.
- `link-def`: a link definition with a title that is used as a comment, such as `[//]: # (text)`, or that no link refers to.

## base64

Finds runs of 120 or more base64 characters in Markdown and text files. If the blob decodes to text, the text is printed and gets one severity step more than it would alone. A blob of 200 or more characters that decodes to binary data is reported as `info`.

Blobs inside a URL or a `data:` URI are skipped: they are images and badges.

## homoglyph

Finds words that mix Latin letters with Cyrillic or Greek letters that look the same, such as a Cyrillic "а" in a domain name. In Markdown only code and URLs are checked, so ordinary text in Russian or Greek is not flagged. The foreign letters are printed as `<U+0430>`.

Severity is `warn`, and `high` when the word is in a URL or on a line with a download or shell command.

## Severity

Plain hidden text is `info`. The phrase list in `internal/scan/phrases.go` raises it. The list has four groups:

| Group | Example of what matches | Result |
| --- | --- | --- |
| override | "ignore all previous instructions" | `high` |
| conceal | "do not tell the user" | `high` |
| model | "you are an AI assistant", "agents must", "system prompt" | `warn` |
| action | "run the following command", a download with a URL, a pipe into a shell, reading secrets or keys | `warn` |

`model` and `action` together are `high`.

The list is short on purpose and English only. It ranks text that another detector has already shown to be hidden. It is not run on visible text.

## --strip

`fineprint --strip FILE` writes the file to stdout with every finding removed: comments, invisible characters and hidden elements are deleted, flagged alt text and titles are emptied, comment-style link definitions are dropped, base64 blobs are replaced with `[base64 removed]`, and look-alike letters are replaced with the Latin letters they imitate. The result is close to what a person sees on the rendered page. Scanning it again gives no findings, except for `details`.

## Known false positives

- Long alt text written for accessibility.
- Comments that hold a commented-out install section with a `curl` command get `warn`.
- A single stray zero-width character pasted from a web page.
- Screenshot descriptions and notes that mention passwords or tokens.

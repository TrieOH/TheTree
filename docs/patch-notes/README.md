# Patch notes

What changed in each product, written by us for the people who use it. Each product has one file here, for both its API and its website.

## Writing a note

Add it at the top of the product's file, under the `# Name` line. The newest note is always first.

```md
## Safer logins

- **Date:** 2026-12-21
- **Tag:** identityx/v0.61.0
- **Type:** new
- **For:** users, developers

Repeated failed logins now have to wait before trying again.
```

| Field | What goes in it |
| --- | --- |
| Date | The day of the release, in Brazil |
| Tag | The release it is about. An `identityx/` tag is the API, an `identityx-ui/` tag is the website, a `cli/go/wspr/` tag is the command |
| Type | `new`, `improved`, `fixed` or `breaking` |
| For | `users`, `developers`, or `users, developers` |

The text below the fields is normal Markdown. One release can have several notes, but a note has one tag. When the API and the website ship at different times, write one note for each.

A note becomes public when it reaches `main`, so merge it on the day of the release, right before the tag. If you forgot one, add it at the top with today's date and the old tag.

## Images

Put them in `assets/patch-notes/<product>/` and link them from the note:

```md
![The new welcome email](../../assets/patch-notes/identityx/2026-12-22-new-emails.webp)
```

Say what the image shows between the `[ ]`. The limit is 500 KB. This repo is public, so take screenshots with a fake account.

## What gets checked

`tools/patch-notes.py` checks the format when you commit. When a tag is pushed, it checks that the release has its note and that the note has that day's date:

| Release | Below 1.0 | 1.0 and up |
| --- | --- | --- |
| Major | - | Needs a note |
| Minor | Needs a note | Asks you |
| Patch | Asks you | Nothing |
| `-hotfix.N` | Nothing | Nothing |

The deploy runs the same check, for tags made on GitHub. It stops a release that needs a note. Where the hook would ask, it only warns.

A product joins by adding its file here.

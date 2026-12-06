---
name: hunsu
description: Design HTML pages with hunsu, a local design tool that renders the design folder in the browser. Use when the user asks to create, change or polish a page or the design system ("make a landing page", "make this bigger", "clean up the layout") in a project with a hunsu design folder, or asks about what they see in hunsu. Not for developing hunsu itself.
---

# hunsu

How to use the tools and the design rules are in the hunsu MCP server's instructions. This skill adds only which folder to use, how to check the result, and when to call the reviewer.

## Folder

Every hunsu tool takes `folder`, the design folder. Leave it out to use `design/` in the project. Pass it when the user names another folder, or when `get_context` shows the page they mean is elsewhere. A relative path is relative to the project. Calling a tool starts hunsu for that folder and opens the browser.

## Check the result

After editing, look at the page with `screenshot` before reporting. When the layout changed, check desktop (the default width) and mobile (`width: 390`). Confirm the requested change is actually visible.

## Reviewer

You talk with the user, decide and edit. The `design-reviewer` agent critiques the rendered page from a fresh context and does not edit.

- Call it only after creating a page or changing a layout substantially. Not for small changes such as a color or a line of copy.
- Start a new one each time. Do not fork or continue a previous one.
- Brief it with only: the design folder's absolute path, the page file names to review, the user's request in the user's own words, and the widths to check (desktop, mobile).
- Do not include your own assessment or what you changed, so it does not drift toward your conclusion.

Its findings are evidence, not verdicts. Apply those the screenshots confirm and that are within the request and `DESIGN.md`. Show matters of taste or anything out of scope to the user and let them choose.

When reporting, say what changed, which findings you applied and which need the user's call, and that Undo in the browser returns to before the edit.

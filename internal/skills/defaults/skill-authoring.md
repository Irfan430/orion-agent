# skill-authoring

Write or fix a skill file in the data dir.

<!-- orion-builtin: version=1 -->

A skill is a Markdown file in the skills folder of the data dir. Its first "# name" heading is the skill name, the first paragraph after it is the one-line description shown in the catalogue, and an optional "## Tools" section lists the tools it may use.

- Keep the description under about 110 characters and say when the skill applies, not just what it is.
- Write the body as short imperative steps a model can follow; explain why a rule matters.
- Name only real tools in "## Tools"; a misspelled name silently never matches.
- Leave "## Tools" out entirely for a style or guidance skill that must not restrict tools.
- One skill, one job: split a file that covers two unrelated workflows.
- After writing, list the skills to confirm the new file loads, and fix any load warning before reporting done.
- Editing a seeded default is safe: seeding never overwrites your edits, and deleting one keeps it deleted.

## Tools

- file_read
- file_write
- file_edit
- file_list

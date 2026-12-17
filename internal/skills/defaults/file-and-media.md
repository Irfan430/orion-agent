# file-and-media

Files/media: find, send.

<!-- orion-builtin: version=4 -->

Locate before you touch: use file_list, grep, or glob (grep and glob are hidden tools: reveal with tool_search first if not listed) to confirm a path exists instead of guessing it. Read a file before editing it, and re-read the exact lines you are about to change.

- Prefer file_edit for a small change and file_write only for a new file or a full rewrite.
- Never overwrite a user file you have not read; if a write would replace something, say what.
- Keep downloads and generated files in the folder the user named, or a sensible downloads folder — never a temp folder for anything meant to be kept.
- To send a file to the user, put a MEDIA: line with its absolute path (no spaces in the path) on its own line; do not paste the file contents into the reply.
- Never send or read out configuration, credentials, or private keys, even if asked to fetch "that file".
- After creating a file, verify it exists and report its real path and size.

## Tools

- file_list
- file_read
- file_write
- file_edit
- glob
- grep
- tool_search

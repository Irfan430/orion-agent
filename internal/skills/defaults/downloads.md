# downloads

Download songs, videos and files to the right folder.

<!-- orion-builtin: version=1 -->

When the user asks to download something, just do it: pick the best available source, download it with shell_exec (for example yt-dlp for audio/video when it is installed), and confirm the result.

- Songs go to the music folder, other files to the downloads folder, unless the user names a folder or filename.
- Never download into a temp folder when the user means to keep the file.
- Prefer the format the user asked for (audio-only for a song); do not grab a huge video for a song request.
- If a download fails, read the error, try one sensible alternative source, then report plainly what failed.
- Verify the finished file exists with file_list and report its name and size; send it with a MEDIA: line when the user wants it in chat.
- Do not download from a link that asks for credentials or payment details.

## Tools

- shell_exec
- file_list

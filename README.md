# Zip It

**Zip files. Split them into parts. Join them back. That's it.**

Zip It is a small, free, open-source archiver for Windows (with an
Android companion app) built to do one job without the clutter:
compress files — optionally split into upload-friendly parts — and
extract archives back, including split sets.

No ads. No tracking. No account. No "premium" upsell.

![Zip It desktop](screenshots/desktop.png)

![Right-click menu](screenshots/right-click.png)

<img src="screenshots/android.png" width="320" alt="Zip It on Android">

## Why

Sending a big file somewhere with a size limit (Discord, email, a
chat app) usually means splitting it into parts — and most tools
make that a buried, confusing option. Zip It puts the split size
right on the main screen:

- **None** — one archive
- **10 MB** — Muse / chat uploads
- **25 MB** — Discord free tier
- **50 MB**
- **Custom** — any size in MB

Split ZIPs use the standard spanned format
(`name.z01`, `name.z02`, …, final part `name.zip`), compatible with
Samsung My Files, 7-Zip, and Info-ZIP. 1 MB = 1,000,000 bytes,
matching Samsung.

## Features

- One window: add files (button, drag-and-drop, or right-click in
  Explorer), pick **ZIP** or **7z**, pick a split size, one
  **Compress** button
- Drop an archive in and the button becomes **Extract** — ZIP, 7z,
  and RAR, including split sets
- Optional Explorer right-click menu (per-user, no admin needed):
  right-click → Show more options → Zip It → Compress / Extract
- Clear progress bar and a done popup — no guessing whether it
  finished
- Folders zip recursively with structure preserved
- Command-line mode too (see below)

Creating RAR archives isn't possible — RAR is proprietary to
WinRAR/RARLAB. 7z covers the same job, and Zip It extracts RAR
fine.

## Download

Grab `ZipIt.exe` from the
[Releases](../../releases) page. It's a single portable file —
no installer. (Windows SmartScreen may warn because the app isn't
code-signed; choose "More info" → "Run anyway".)

Android companion: `ZipIt.apk` (zero permissions) splits and joins
the same format on your phone.

## Command line

    zipit file1 [file2 ...]     zip them (asks about splitting)
    zipit -s 25 file1 ...       split into 25 MB parts
    zipit -s 0 file1 ...        one zip, no split
    zipit -o name file1 ...     name the archive "name"
    zipit name.zip              join name.z01... + name.zip, extract

## Build from source

    go build -o zipit .                               # Linux
    GOOS=windows GOARCH=amd64 go build -o ZipIt.exe . # Windows

## Support

Zip It is free and stays free. If it saved you some hassle and you
want to chip in: **https://ko-fi.com/simpleappsguy**

Custom one-job app commissions are open on Ko-fi too.

## License

GPL-3.0. Uses parts of the 7-Zip program (7z.exe/7z.dll on
Windows, 7zz on Linux), licensed under the GNU LGPL.
Source code: www.7-zip.org

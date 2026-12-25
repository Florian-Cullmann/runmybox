# File previews on the signed-in desktop

[Issue #27](https://github.com/Florian-Cullmann/runmybox/issues/27) uses the [File Manager and share API from #19](smb.md#file-manager). It covers [APP-01 and APP-07](../requirements.md#applications-and-virtualization), [FILE-02 and FILE-04](../requirements.md#files-and-collaboration) and [DEV-05](../requirements.md#contribution-and-development). The scope below records the guest decision for [Q-10](../open-questions.md#files-and-permissions).

## Formats

Each file must fit the current **1 MiB** share limit. The signed-in desktop reads the complete file on demand. The standalone sample keeps its local examples.

| Format | Generated input | Safari 27.2 result |
| --- | --- | --- |
| PDF | `Survey.pdf` | [Two pages](../images/previews-document.webp). North pier, 4 m on page 1 and South pier, 6 m on page 2. Both navigation directions worked. |
| UTF-8 TXT, CSV | `Notes.txt`, `Depth.csv` | Literal text matched the originals, including the degree sign and line breaks. |
| JPEG, PNG, WebP | `Lake.jpg`, `Lake.png`, `Lake.webp` | [Decoded images](../images/previews-image.webp) at 480 × 270 for JPEG and PNG and 1672 × 941 for WebP. Both `.jpg` and `.jpeg` select JPEG. |
| MP3, PCM WAV | `Tone.mp3`, `Tone.wav` | [Audio controls](../images/previews-audio.webp) played, paused and sought to 1.5 s. WAV used 16-bit PCM. |
| MP4 with H.264 and AAC | `Pattern.mp4` | [Video controls](../images/previews-video.webp) played, paused and sought in the four-second 480 × 270 clip. |
| Unsupported or damaged | `Sample.html`, `Broken.mp4` | [Supported formats](../images/previews-unsupported.webp) appeared without fetching HTML. Invalid MP4 bytes produced a playback error. |

The [document viewer](../../ui/src/apps/document-viewer) decodes UTF-8 strictly. It loads the bundled PDF.js library and worker for PDFs and draws one page at a time on a canvas up to 1400 × 1800 pixels. Password entry, interactive forms and links are outside this preview. The [media viewer](../../ui/src/apps/media-viewer) checks file headers and uses typed, temporary blob URLs. Playback requires a compatible browser decoder. The MP4 row identifies the tested codecs. The viewer checks the container and delegates decoding to the browser.

## File access

[File Manager](../../ui/src/apps/file-manager/ServerPreview.tsx) calls `readPreview(item, token, signal)` on each supported open, including a repeat open in the same pane. It sends the current revision and, for nested files, the folder ID to the existing [content route](smb.md#file-api). Only the name and returned bytes reach the viewer. Switching files cancels the previous request, ignores late responses and releases the current worker or media source.

Revocation takes effect on the next server request. Bytes already delivered to a browser cannot be recalled. The service returns downloads with `Cache-Control: no-store`. No shared preview cache or public file URL is required.

| Check | Observed result |
| --- | --- |
| Robin and Morgan with Field team access | Both read all 11 original files from `inbox` byte for byte. Every stale revision returned 409. |
| Morgan requesting Robin’s private share | Listing and content requests returned 404. |
| Robin removes Morgan from Field team | Morgan’s existing session received 401 for all 11 reads. Reopening the same video returned Safari to sign-in. |
| Morgan signs in again without the grant | [Only the private share remained](../images/previews-withdrawn.webp). Listing the hidden Inbox and reading all 11 paths returned 404. Robin could still read every file. |

## How to test

Use the [guest prerequisites](debian-guest.md#start-and-stop), Safari, macOS `cupsfilter` and FFmpeg with libx264, AAC and libmp3lame. The [sample generator](../../scripts/preview-files.sh) uses the repository wallpaper, a test pattern and a sine tone. Use one disposable guest at a time.

1. From the repository root, run `npm run dev -- --server smb`. Verify the temporary certificate as in the [sign-in review](local-sessions.md#how-to-test). Leave the launcher running.
2. In a second terminal at the repository root, run the commands below. Enter Morgan’s temporary **SMB** password. Check for 11 generated files and the original `Read me.txt`.

```sh
samples=$(bash scripts/preview-files.sh)
COPYFILE_DISABLE=1 tar --no-xattrs -cf - -C "$samples" . |
  LIMA_HOME="$HOME/.runmybox-lima" limactl shell --workdir / review sh -c \
  'mkdir -m 700 /tmp/previews && tar -xf - -C /tmp/previews'
LIMA_HOME="$HOME/.runmybox-lima" limactl shell --workdir /tmp/previews review \
  smbclient //127.0.0.1/inbox -U morgan -c 'prompt OFF; mput *; ls'
```

3. Sign in as Morgan at the [local desktop](https://127.0.0.1:8443/) with the **desktop** password. Maximize **File Manager**, open **inbox** and choose **Split view**. Press Enter on the PDF, switch pages, then double-click files in the other pane. Check the [format table](#formats), enlarge a video, reduce it and switch to CSV. Playback should stop. Select the video again.
4. In a separate Safari profile as Robin, [remove Morgan from Field team](folder-access.md#how-to-test) and confirm. In Morgan’s window, press Enter on the same selected video. Verify the [access results](#file-access). Press Enter in the launcher to discard the guest. The directory printed by `printf '%s\n' "$samples"` contains only the generated Mac inputs.

## Proof of Done

The tests used revision `b904349` based on `main` at `f4007f3`. Each disposable Debian guest reported fixture SHA-256 `f7840817a320b675a6ff1d9fd0a934bbe3b974f9b5e758726b9270545f79ee9e` before adding the samples. The tables record the SMB, HTTPS and SafariDriver results. Safari accepted the temporary certificate for the run. The separate HTTPS client verified the guest fingerprint and submitted Robin’s membership change. Playback checks used muted players, advancing playback time, pause, seek and source removal. Audible output was not assessed.

| Independent check | Result |
| --- | --- |
| `npm test -- apps/document-viewer` | 5 passed, including literal text, PDF paging, errors and worker cleanup. |
| `npm test -- apps/media-viewer` | 9 passed, including format selection, decode errors and URL cleanup. |
| `npm test -- apps/file-manager` | 25 passed, including a repeated open with simulated 403 and a late response from another pane. |
| `npm run check` | Type check, 177 tests and production build passed. |
| `go test ./...`, `go vet ./...`, Linux arm64 vet | Passed. |
| `npm run dev -- --server auth-check` | 36 Linux tests passed. |

### Compatibility with uploads

[Issue #21](https://github.com/Florian-Cullmann/runmybox/issues/21) owns upload and resume. The viewers use the same file reads with or without uploads. A temporary combination of `b904349` and the upload worktree at `61ce4c0` merged cleanly. The build, 181 frontend tests, host Go tests, both vet targets and 39 Linux tests passed.

SafariDriver supplied ten generated files to the upload input. A second Morgan session sent the first 64 KiB of `Pattern.mp4` through the upload API. Neither account could list or preview the partial file. Only Morgan saw the pending upload. Safari rejected a changed file of the same name and size before resuming with the original. Both accounts then read identical bytes for all 11 files. The [expanded video](../images/previews-expanded.webp) played with the controls in view.

The format and revocation checks passed again on the combined build. After Robin restored membership, a fresh Morgan session read all 11 originals. Robin received 404 for a private PDF under Morgan’s Documents.

The combined `npm run dev -- --server smb-check` also passed. An SMB change blocked continuation with 412. Discarding the remainder preserved both the completed upload and the file occupying the target. An independent resume and retry produced the original binary contents over SMB. All test guests were discarded.

# Contributing to RunMyBox

You can work on the UI without a NAS, Docker, Go or a virtual machine. Documentation changes need no local setup.

## Local UI quickstart

Start in the root of a clean checkout with **Node.js 22.12 or newer** and **npm 10 or newer**. Check with `node --version` and `npm --version`. The first run needs access to the npm registry unless the packages are cached.

```sh
npm run dev
```

1. Wait for Vite to print the local address. Open [http://127.0.0.1:5173/](http://127.0.0.1:5173/) in **Safari** yourself. The command starts only the local UI server. It opens no browser and starts no backend, containers or VM.
2. Select **Notes** twice and enter different sample text in each window. Use the taskbar magnifier to find **Stopwatch**, press Enter and start it. Select a numbered Notes icon in the taskbar to return to that note. Drag a title bar to move a window and drag a corner to resize it. Compare the [Safari screenshot](docs/images/windows-overlap.webp). Close one note and confirm the other text and running timer survive. The preview keeps everything in memory until reload.
3. Press **Ctrl+C** in the terminal to stop. Reload the page to confirm the server is gone. Run the same command again and reload to verify the restart.

The first start or check runs `npm ci` automatically. Subsequent runs reuse the installed packages offline. Changes to `package.json`, `package-lock.json` or the Node.js binary interface trigger a fresh install.

If port 5173 is busy, stop your previous preview before retrying. Vite will not switch ports silently.

## Optional Debian guest

For Linux file reviews on an Apple silicon Mac, install [Lima](https://lima-vm.io/docs/installation/) 2.3 or later and run `npm run dev -- --server`. This opens a shell on generated data. Type `exit` to discard the whole guest. The [guest guide](docs/development/debian-guest.md) covers isolation, disk space, repeatable checks and resource measurements.

To review [local sign-in](docs/development/local-sessions.md#how-to-test), also install Go 1.25 or newer and run `npm run dev -- --server desktop`. This starts a separate HTTPS review with a temporary account. Press Enter to discard it. To test first setup and service restarts, use the separate [persistent account review](docs/development/persistent-accounts.md#how-to-test).

## Focused checks

- **UI or tooling.** Run `npm test` for the component and registry tests, or target a module with `npm test -- apps/notes`. Run `npm run check` for strict TypeScript checks, all tests and a production build in `ui/dist/`. Expect a successful exit. Check the affected behavior in Safari. For startup changes, repeat the quickstart in a fresh checkout and confirm `git status --short` stays empty.
- **File Manager.** Use the [sample walkthrough](docs/development/built-in-apps.md#file-manager-sample) for isolated UI checks or [test real shares](docs/development/smb.md#file-manager) in the guest. Run `npm test -- apps/file-manager` for focused checks.
- **Translations.** Follow the [language pack guide](docs/development/localization.md). Run `npm test -- i18n` to check the dictionaries, then try the language switch and error example in Safari.
- **Debian guest.** Run `npm run dev -- --server check` twice, sequentially. Expect matching fixture hashes, passing access and move checks and a discarded guest after each run.
- **System updates.** After `npm run check`, use `./scripts/update-review.sh` for the [Safari walkthrough](docs/development/system-updates.md#how-to-test). The separate USB check uses generated media and verifies two updates and automatic fallback. See [console recovery](docs/development/console-recovery.md#how-to-test) for interrupted activation and full boot storage.
- **Emulated USB boot.** Follow the [boot and replacement review](docs/development/usb-boot.md#how-to-test). Expect three offline desktop checks, a stopped boot without account storage and unchanged USB and data images.
- **Local sessions.** Run `go test ./...` and `go vet ./...`. Run `npm test -- session/ apps/settings` for the UI and `npm run dev -- --server auth-check` for the offline Debian checks. Expect rejected invalid sessions and a discarded guest. Follow the [two-account review](docs/development/folder-access.md#how-to-test) for permissions changes.
- **Operator tools.** Run `bash scripts/guest/operator-tools.sh --check` with the [guest prerequisites](docs/development/operator-tools.md#how-to-test). Expect a separate process list, denied ungranted access and no test shells left after lock, sign-out or withdrawal.
- **SMB and file API.** Run `npm run dev -- --server smb-check` on the [guest setup](docs/development/smb.md#how-to-test). It downloads Debian packages before isolation. Expect paired file comparisons, conflict and revocation checks, and guest cleanup. Run guest checks one at a time.
- **Persistent files.** Run `npm run dev -- --server lan-check` with 24 GiB free for the [isolated LAN review](docs/development/persistent-lan.md#how-to-test). Expect matching files after reboot, blocked access after revocation and no writes below a missing mount.
- **Storage.** Follow the [guided expansion review](docs/development/storage-expansion.md#how-to-test). Run `npm run dev -- --server storage-check` with 24 GiB free for a fresh virtual RAID5 pool. Expect no writes on cancellation and matching files and permissions after expansion.
- **Custom containers.** Run `go test ./server/containers && go test ./server -run TestContainers` and `npm test -- apps/containers`. The [container review](docs/development/custom-containers.md#how-to-test) uses Debian packages, generated data and a separate Docker helper in the disposable guest.
- **Reference services.** Use `python3 -B -m unittest discover -s scripts/guest/references` for the local guards. With 24 GiB free, `npm run dev -- --server references-check` downloads six pinned images and checks [three upstream apps](docs/development/reference-services.md#how-to-test) in isolated Debian. Expect a verified restart after each interrupted update.
- **Documentation.** Follow the changed links and instructions from a contributor's perspective. Update the quickstart when prerequisites, commands or expected results change.

## Find a small first contribution

The [sample workspace walkthrough](docs/development/sample-workspace.md#independent-walkthrough) is a small documentation review you can do independently. Before picking up another issue, check its prerequisites and confirm that the work is in scope.

- Read a [user scenario](docs/vision.md#a-day-on-the-desktop) and check whether the [requirements](docs/requirements.md) capture the outcome.
- Find two plausible interpretations of a requirement and give a short example where the difference matters.
- Improve a link, clarify an unfamiliar term or suggest how to check an [unverified assumption](docs/open-questions.md) safely.

For example, **DESK-06** calls for recovering the last sentence typed in the built-in editor. A useful review question is what happens if the user switches devices before that sentence reaches the server.

## Propose a change

1. Describe the problem, who encounters it and the outcome you expect. Cite existing IDs where relevant.
2. Keep the change focused. Use clear English and realistic, fictional examples. Leave private information out of files, screenshots and review discussions.
3. Mark new proposals and uncertainties explicitly. Raise a change in scope for discussion before presenting it as an agreed requirement.
4. Check the affected links, examples and related documents. Explain any dependencies on other work.

Discuss larger changes in the issue before starting, especially changes to shared interfaces. Reviewers should acknowledge contributions promptly, distinguish blockers from suggestions and explain how to verify a fix. If a review will take time, let the contributor know.

## Proposing a built-in app

Start with the [working examples and module interface](docs/development/built-in-apps.md#local-examples). List the files your app would own, the services it needs and the state each window should recover. Explain how to test the app independently and identify any prerequisite changes to shared interfaces.

## Licensing

RunMyBox uses [AGPLv3](LICENSE) (`AGPL-3.0-only`). When proposing third-party material, identify its source and license so reviewers can assess compatibility. Any additional [contributor terms](docs/open-questions.md#licensing-trade-off) remain undecided. Follow the [source and notice check](docs/development/source-access.md#how-to-test) to match a test build with the source offered to recipients and network users.

## Working with AI

AI-assisted contributions are welcome. Read the entire change yourself, check its claims and make sure you can explain the result. Provide checks that another person can repeat. If a tool suggested a technical solution, distinguish what you verified from what still needs investigation.

## Submit for review

Open a pull request from your branch or fork against `main`. Use the [template](.github/pull_request_template.md) to link the issue and list prerequisites. In **How to test**, give short steps, the expected result and a preview link when available. In **Proof of Done**, report what you actually checked, the results and any gaps. Include [screenshots](docs/development/workflow.md#proof-of-done) for visible changes when possible.

The project owner reviews and merges each change manually. See [review and merge](docs/development/workflow.md#review-and-merge) for both contributor and owner-authored requests.

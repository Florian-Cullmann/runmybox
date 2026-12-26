# Match a build to its source and notices

[Issue #50](https://github.com/Florian-Cullmann/runmybox/issues/50) · [CORE-09](../requirements.md#project-principles-and-operating-context) · [Q-01](../open-questions.md#licensing-trade-off)

Original RunMyBox code uses [AGPL-3.0-only](../../LICENSE). No additional contribution terms have been approved. The [contribution guidance](../../CONTRIBUTING.md#licensing) asks for provenance and license information for third-party material. Dependencies, Debian packages, artwork and app images need their own review.

The example below is a temporary distribution rehearsal. It changes a copy of the desktop preview, builds a Linux ARM64 server and tracks both outputs. It does not publish a release or add source links to production endpoints.

## How to test

Start with a clean committed checkout, the [UI dependencies](../../CONTRIBUTING.md#local-ui-quickstart), Python 3.12 or later and Go 1.25 or later with the modules cached. Run `python3 scripts/check-sources.py`. The [check](../../scripts/check-sources.py) uses the current commit, rejects tracked edits, excludes untracked files and makes two builds in temporary directories. It serves a fixed set of files on a random loopback port and removes the test directory on exit.

For a manual check run `python3 scripts/check-sources.py --interactive` and open the printed loopback address in Safari. Press Enter in the terminal to finish verification. A manual browser download stays in the browser's download location.

| Who is checking | How to locate the matching copy |
| --- | --- |
| Recipient of the test directory | Open `source/build.json` beside `runmybox` and `ui/dist`. Compare the SHA-256 of each output and of `source/project.tar.gz` and `source/notices.json` with that record. For example, on macOS run `shasum -a 256 runmybox source/project.tar.gz source/notices.json` from the directory root. |
| User of the modified desktop | Use **Source code**, **Licenses** and **Build details** at the top of the desktop. Each links directly to the corresponding file under `/source/`, without a login or fee. The test fetches the page and assets, follows all three links and compares the responses with the recipient's files. |
| Contributor reproducing the result | Check the base revision, date and modified paths in `SOURCE-REVIEW.json` inside the archive. The test adds a preview entry point and the source offer in `ui/index.html`. Use the delivered tree, including these changes. Building only the base revision would omit the changes. |

The archive includes the project sources, build scripts, dependency locks and [license](../../LICENSE). The checker rebuilds from the HTTP copy with the same local toolchain and dependency cache. It compares all output hashes and notices. A digest in the same directory detects inconsistent files but does not authenticate the publisher.

[Safari screenshot of the modified preview](../images/source-access.webp)

## What a distributor needs to check

The [license text](https://spdx.org/licenses/AGPL-3.0-only.html) controls. Use the actual build, modifications and delivery method when assessing the following cases.

- **Source and binaries.** Preserve applicable copyright, license and warranty notices. Mark changes and their dates. Under sections 1 and 4–6, identify the preferred source for editing, the scripts and interface definitions needed to build, install, run and change the covered work, and any covered dependencies. Check the system library and general-purpose tool exclusions individually. For a download under section 6(d), offer equivalent access to matching source at no extra charge from the designated location. Keep it available for the required period. Choose the appropriate section 6 method for physical delivery.
- **Modified network service.** Under section 13, prominently offer every remote user of the modified program free network access to the corresponding source of that version through a standard download mechanism. Include local patches, including any incorporated covered GPLv3 work as required. Check signed-in, public and guest surfaces separately. A link to a moving default branch cannot identify local changes.
- **Devices.** Assess whether a transfer involves a qualifying User Product, including consumer products and items for a dwelling. When section 6 applies to object code in, with or specifically for that product and possession and use transfer for a fixed term or permanently, include the required installation information with the source. Document the procedures and any authorization material needed to install and run a modified build. Check the exception when neither the distributor nor a third party retains the ability to install modified code. Test an owner-controlled installation path on the actual device. The [signed update experiment](system-updates.md) does not establish one.

## Component sample

| Component in the test | Evidence and remaining checks |
| --- | --- |
| Linux ARM64 server | [Go build information](https://go.dev/doc/go1.25) identifies Go 1.27.5, `github.com/hanwen/go-fuse/v2` v2.12.1 and `golang.org/x/sys` v0.41.0. The checker validates module identities against [go.sum](../../go.sum), runs [module verification](https://go.dev/ref/mod#go-mod-verify) and includes installed BSD-style notices and available patent files. |
| Browser | [Vite's license report](https://vite.dev/config/build-options.html#build-license) listed React and React DOM 19.3.1 and scheduler 0.28.0 under MIT, and pdfjs-dist 5.4.624 under Apache-2.0. The test compared names, versions and license identifiers to [the lockfile](../../package-lock.json) and texts to the installed package files. Check embedded worker code, extra codecs, fonts and [Apache notices](https://www.apache.org/licenses/LICENSE-2.0) before shipping. |
| Debian | The example records the ARM64 image URL and SHA-512 from the [Lima profile](../../scripts/guest/debian.yaml). This image is a separate development input. Retain the package manifest and exact sources for each actual image assembled for delivery. |
| Applications | The [App Store review](store-installation.md) uses generated packages. For each third-party image, record the publisher, platform, immutable manifest and layer digests, source version, license files and redistribution permissions. Check separately distributed images and images shipped with a device individually. Catalog approval does not grant redistribution rights. |

### Independent Debian check

Run `npm run dev -- --server` using the [guest prerequisites](debian-guest.md#start-and-stop). In the disposable Debian shell inspect the binary owner and installed notices.

```sh
dpkg-query -S /usr/bin/ls
dpkg-query -W -f='${binary:Package} ${Version} ${source:Package} ${source:Version}\n' coreutils bash
sha256sum /usr/bin/ls /usr/share/doc/coreutils/copyright
grep '^License:' /usr/share/doc/coreutils/copyright | sort -u
exit
```

The pinned Debian 13.8 guest had 321 installed packages. The owner of `/usr/bin/ls` was coreutils 9.7-3, from source coreutils 9.7-3. Its [Debian source record](https://packages.debian.org/source/trixie/coreutils) identified the matching source descriptor, upstream archive and Debian changes. The installed copyright file included GPL-3+ and additional terms for some files. Bash illustrated why both versions matter. The installed binary was 5.2.37-2+b10, from source 5.2.37-2.

Follow [Debian Policy on copyright information](https://www.debian.org/doc/debian-policy/ch-docs.html#copyright-information), including references to shared license texts. Resolve superseded versions from a retained source collection or the [Debian archive](https://snapshot.debian.org/). Check every added package and build change. An image checksum or a mirror link alone cannot satisfy all source obligations.

## Proof of Done

Two runs on Apple silicon with Node 26.7.0 and Go 1.27.5 used [base b76c089](https://github.com/Florian-Cullmann/runmybox/commit/b76c089f3c921d765e33c8e2a9a2fe295e5d9e2f) and the example changes dated 2026-12-26. Recipient and HTTP copies matched. Rebuilding the downloaded tree reproduced 29 outputs and eight notice entries. The preliminary Safari 27.2 check retrieved the archive without credentials and matched its hash to that run's build record.

| Sample | SHA-256 |
| --- | --- |
| Modified project archive | `f196b2028177a56f512c889db4cfff52af9917829234118202b75f3633632d69` |
| License and component notices | `f13fdd99ee662aa08266c09edad7475b2d3d921f709d8f5b2cce9ac658abbd7c` |
| Linux ARM64 executable | `354aeef966bbb912b51d490e6abb9993e870c88c144105095c5e664d304a0c1f` |
| Debian coreutils copyright file | `3a63d4b11a7ba4c1c17175072ea28e07b0f80c7bc1ca042b27431fe65a14755b` |

Focused checks rejected a changed revision, archive, notice file and binary digest. Another commit, modification date, toolchain or dependency set can change these values.

**Open before distribution.** Review the actual release contents and complete corresponding source, including dependency source availability, all notices, artwork provenance, Debian modifications and external images. Confirm the delivery and retention method, source visibility on every hosted interface and installation rights on the intended hardware. The test used the same cached dependencies twice. It did not rebuild the entire OS from source, verify an independent toolchain or establish release compliance.

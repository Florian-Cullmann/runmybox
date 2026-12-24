# Sample workspace

Use this fictional workspace for [desktop reviews](built-in-apps.md#review-walkthrough) and [isolated Debian file tests](debian-guest.md). It defines repeatable inputs and expected results for [#4](https://github.com/Florian-Cullmann/runmybox/issues/4) · DEV-01, TEST-03, FILE-02, FILE-03 and UX-04. The [server access walkthrough](server-access.md#review-walkthrough) adds an app and revocation cases. [Conflict handling](../open-questions.md#files-and-permissions) remains open.

## Starting tree

The starting view belongs to **Robin**, a member of **Field team**. A trailing slash denotes a directory. Generate each text file from the text after the vertical bar, encoded as UTF-8 with one final newline. In the CSV, expand the literal `\n` to a line break. Use the bundled [mountain lake](../../ui/src/desktop/lake.webp) as the image. Generate the binary test file from 1,048,576 zero bytes.

```text
Home/
  Documents/
    Notes.txt | Meet at the pier at nine.
    Field log.txt | The trail is clear.
  Photos/
    Lake.webp
    Caption.txt | Blue hour on the lake.
  Trip plans/
    Route.txt | Follow the north shore.
  Empty/
  Packing list.csv | Item,Quantity\nCamera,1\nBattery,2
  Read me.txt | Field trip materials.
Field team/
  Inbox/
    Notes.txt | Bring a paper map.
  Transfers/
    Sample.bin
Restricted/
```

| View | Robin | Morgan, a second team member | Alex, outside the team |
| --- | --- | --- | --- |
| Home | Read and write Robin's files | No access to Robin's files | No access to Robin's files |
| Field team | List, read and write | List, read and write | Denied |
| Restricted | Denied | Denied | Denied |

Home is a private view for its owner. Give the other users separate empty homes. Use only a generic entry for Restricted. A denied open, preview, paste or drop must reveal no child names, counts or contents. An allowed visit to Empty shows zero items. A denied operation changes nothing.

## Repeat a case

Start each row from a fresh copy. Use short names **A** for `Home/Documents` and **B** for `Field team/Inbox`. Identify files by path and contents. In particular, A's note says “Meet at the pier at nine.” and B's says “Bring a paper map.” All unmentioned entries remain unchanged.

| Action | Expected result |
| --- | --- |
| Select A's two files, copy to B and skip the conflicting note | A retains both files. B keeps its original note and gains a byte-identical copy of `Field log.txt`. |
| Rename `A/Field log.txt` to `Field Log.txt` | Exactly one copy remains with the new spelling and original contents. On a case-insensitive volume check the directory listing, since both lookups may still succeed. |
| Interrupt a copy of `Field team/Transfers/Sample.bin` to Empty after 4,096 bytes, then cancel | The original still contains 1 MiB. Empty contains no completed or partial destination. A subsequent fresh copy should match all source bytes. |
| Move A's note to B and cancel before confirming a conflict | A and B keep their different originals. No additional entry appears. |
| Repeat the move and keep both, choosing `Notes (2).txt` for the incoming note | A retains only `Field log.txt`. B's original stays unchanged. `B/Notes (2).txt` contains A's note. |
| Repeat the move and explicitly replace the destination | A retains only the log. B contains one `Notes.txt` with A's content. Exercise replacement only on generated data. |

For a reset, discard only the disposable test instance and recreate the starting tree. Compare relative paths, name casing, byte lengths and file contents before continuing. Never reset a home folder or share on a live server.

## Independent walkthrough

Open A and B in separate windows. Before looking at the table, trace a selection of both files in A to B. Identify which note would collide. Predict both listings after skipping the conflict on copy, cancelling a move and keeping both on a separate move. Then compare the predictions with the table. Include the first line of each note in the result so that a swapped source and destination cannot pass.

The [issue evidence](https://github.com/Florian-Cullmann/runmybox/issues/4) distinguishes file-level checks from interaction tests. The [file manager](built-in-apps.md#file-manager-sample) shows Robin’s view without host filesystem access. Its [clipboard and drag operations](built-in-apps.md#file-interactions) affect the in-memory sample until reload. The Debian guest checks local filesystem permissions for all three roles.

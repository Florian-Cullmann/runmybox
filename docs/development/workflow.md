# Development workflow

The [development requirements](../requirements.md#contribution-and-development) apply to human and AI-assisted work. The [development plan](plan.md) lists work by milestone. The [review policy](#review-and-merge) applies to every change after the initial publication. The server test environment and automatic worktree cleanup remain planned.

## Keep parallel work understandable

Aim for one independently reviewable change per task. The reference case is three to four parallel Codex sessions in T3 Code, with a separate Git worktree for each task and manageable disk use. See the [feasibility assessment](../technical-feasibility.md#parallel-development) for dependency handling, GitHub review limits and cleanup risks.

For each active task, make it easy to identify the intended outcome, relevant requirement IDs, session, worktree, branch and pull request if one exists. Keep unrelated changes separate. Two tasks may touch the same file. Resolve overlaps during integration and recheck the combined behavior.

Use the issue's **Blocked by** relationships to identify prerequisites. Check that the required outcomes are available on the intended base before starting dependent work. When a dependency changes, update the GitHub relationship, issue description and plan together. Link the actual pull requests separately so reviewers know which revisions were tested.

For each pull request, make the following clear to reviewers.

| Question | What to record |
| --- | --- |
| What does it depend on? | Link related requests, distinguish prerequisites from related work and state when there are no dependencies. |
| Can work continue? | Say what can be developed and tested independently, and what needs another change first. |
| What should merge first? | Give the recommended order and explain why it matters. Identify which combination was actually tested. |

For example, a file preview change and a change to selection behavior might both touch the file manager. If each works independently, reviewers can check them in either order. If the preview relies on the new selection behavior, identify that prerequisite and test the combination before recommending integration.

### Review built-in apps independently

Apply [APP-07 and DEV-05](../technical-direction.md#app-boundaries) when reviewing app changes. As a practical check, consider two contributors extending the file manager and the built-in browser in parallel. Each should be able to test their app independently and merge either change first. If both need to edit the same desktop file, identify why. For a genuine shared dependency, document the interface change and its consumers so it can be reviewed separately.

## Make testing reproducible

Use the [local UI quickstart](../../CONTRIBUTING.md#local-ui-quickstart) and [focused checks](../../CONTRIBUTING.md#focused-checks) for frontend changes. Stop the previous preview before switching worktrees so the Safari URL serves the intended checkout. The [planned Apple silicon guest](../technical-direction.md#local-testing-on-apple-silicon) is separate. Its resource use is still [under evaluation](../open-questions.md#development-and-testing).

Parallel work should allow sequential review on a shared test system. A reviewer should be able to select one change, check it against known generated data, then repeat with another change and an equivalent starting state. Identify the change and starting data used for each result.

Use real files and real operations. For example, copy generated photos into a share through SMB, open the folder in the browser, move a selection and compare names and contents through both access paths. A screenshot can demonstrate the selection. Verifying the destination and source establishes what happened to the files.

Drive failure, full storage, failed updates and backup restoration must be safe to exercise without risking live data. The necessary isolation and reset procedure remain open. Keep private data, credentials and identifying system details out of examples and evidence.

## Report every completed change

Use both headings below in the task's closing message and in each pull request. The [pull request template](../../.github/pull_request_template.md) also prompts for dependencies and review evidence. Keep the report short enough for someone else to repeat the checks. State relevant gaps and checks that could not be run.

### How to test

Give the starting conditions, short steps and expected result. Include a direct link to a clickable preview for UI changes when available. For documentation, point to a specific reading path, requirement or link that a reviewer can check.

### Proof of Done

Describe the actual result and how it was verified. Include screenshots for visual changes when possible, using generated data. For other changes, give focused check results or observable before-and-after evidence. Distinguish completed checks from proposed tests.

## Review and merge

The owner authorizes the initial publication to an empty repository. After that, every change to `main` goes through a pull request. Automatic merging stays off. **The project owner personally makes the final merge decision for each revision.**

### Review a change

1. Target `main` from a separate branch or fork. Link the issue, identify prerequisite pull requests and explain the intended merge order. For larger changes, agree on scope and shared interfaces in the issue first.
2. The author reads the full diff and supplies reproducible evidence for the current revision. For AI-assisted work, explain the change, what a person checked, the observed results and any remaining uncertainty. A generated review alone is insufficient.
3. The owner checks the diff, the tested commit, prerequisite outcomes and the results. Resolve review threads. If the branch changes, review the new revision and repeat affected checks before merging.

| Author | Final review and merge |
| --- | --- |
| Independent contributor | The owner reviews the contributor's pull request, requests corrections as needed and personally confirms the merge on GitHub once satisfied. Contributor approval or passing checks alone cannot merge it. |
| Owner, including work submitted through the owner's account | The owner reviews the complete diff, records the checks they personally performed in the request and confirms the merge on GitHub. GitHub [does not accept an author's approval of their own request](https://docs.github.com/en/pull-requests/how-tos/review-pull-requests/approving-a-pull-request-with-required-reviews). Seek another reviewer when helpful. |

### Enforcement and limits

Two [branch rulesets](https://docs.github.com/en/repositories/configuring-branches-and-merges-in-your-repository/managing-rulesets/about-rulesets) apply together to `main`.

- **Require pull requests and protect history.** Everyone, including administrators, must use a pull request and resolve review threads. Force pushes and deletions are blocked. No actor can bypass these rules. The required approval count is zero so a solo owner can complete an owner-authored request.
- **Owner merge only.** A separate update restriction gives only the named owner account a [pull-request-only bypass](https://docs.github.com/en/rest/repos/rules). This permits the final merge through a pull request. It grants no direct push exception. No administrator role, automation account, app or deploy key has a bypass. Administrators with ruleset management rights can still change the rules.

**Unattended work.** Keep owner credentials and ruleset administration out of unattended sessions. Use read-only access for inspection or a separate identity without merge or administration rights for contributions. GitHub sees the identity behind a credential. It cannot distinguish an owner click from a program using the same owner credentials. Agents must never approve, merge, enable auto-merge or change review controls on their own.

### Verify without merging

Read the default branch, automatic merge setting, effective rules for `main` and both rulesets' bypass lists. Walk through each author path above. In both cases the request must be mandatory and the owner must be able to finish it after resolving conversations. A separate automation identity must have no path through the update restriction. Record the reviewed revision, redacted settings, expected decisions and any checks that were only simulated. Do not merge a test request.

## Worktree cleanup

Automatic cleanup is a desired capability after a merge. Remove a worktree only when **all three conditions** are established at cleanup time.

1. All the worktree's changes have been integrated into the intended branch.
2. The worktree is clean and no local work would be lost.
3. No session is still using the worktree.

**Keep the worktree whenever evidence is incomplete.** A closed or merged pull request alone is insufficient. Preserve worktrees with uncertain ownership, extra files, test data or abandoned work until their handling is defined. The [proposed checks for each merge method](../technical-feasibility.md#cleanup-safety) have yet to be validated.

## Technical recommendations

When asked to investigate feasibility, cite official documentation for each recommendation. Identify any practical tests, their conditions and observed results. Separate verified capabilities from limitations, assumptions and choices that still need the project owner's decision. Link the affected [open question](../open-questions.md) and requirement IDs. An investigation alone does not change a requirement.

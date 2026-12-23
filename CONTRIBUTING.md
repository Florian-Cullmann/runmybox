# Contributing to RunMyBox

RunMyBox is in the planning and documentation phase. You can review a requirement or a [planned task](docs/development/plan.md) without a NAS, development environment or running instance.

## Find a small first contribution

The [sample workspace issue](https://github.com/Florian-Cullmann/runmybox/issues/4) is a documentation task that can be reviewed independently. Before picking up another issue, check its prerequisites and confirm that the work is in scope.

- Read a [user scenario](docs/vision.md#a-day-on-the-desktop) and check whether the [requirements](docs/requirements.md) capture the outcome.
- Find two plausible interpretations of a requirement and give a short example where the difference matters.
- Improve a link, clarify an unfamiliar term or suggest how to check an [unverified assumption](docs/open-questions.md) safely.

For example, **DESK-06** calls for recovering the last sentence typed in the built-in editor. A useful review question is what happens if the user switches devices before that sentence reaches the server.

## Propose a change

1. Describe the problem, who encounters it and the outcome you expect. Cite existing IDs where relevant.
2. Keep the change focused. Use clear English and realistic, fictional examples. Leave private information out of files, screenshots and review discussions.
3. Mark new proposals and uncertainties explicitly. Raise a change in scope for discussion before presenting it as an agreed requirement.
4. Check the affected links, examples and related documents. Explain any dependencies on other work.

The project aims to offer clearly marked starter tasks and prompt feedback. Discuss larger changes in the issue before starting, especially changes to shared interfaces. The exact checks for each kind of implementation remain open.

## Proposing a built-in app

Describe what belongs to the [app module](docs/technical-direction.md#app-boundaries) and what it needs from the desktop. Explain how another contributor could test it independently. Call out any changes to shared interfaces so other app authors can coordinate their work.

## Licensing

RunMyBox uses [AGPLv3](LICENSE) (`AGPL-3.0-only`). When proposing third-party material, identify its source and license so reviewers can assess compatibility. Any additional [contributor terms](docs/open-questions.md#licensing-trade-off) remain undecided.

## Working with AI

AI-assisted contributions are welcome. Read the entire change yourself, check its claims and make sure you can explain the result. Provide checks that another person can repeat. If a tool suggested a technical solution, distinguish what you verified from what still needs investigation.

## Submit for review

Open a pull request from your branch or fork against `main`. Use the [template](.github/pull_request_template.md) to link the issue, list prerequisites and include **How to test** and **Proof of Done**. The [reporting guide](docs/development/workflow.md#report-every-completed-change) explains the evidence to include. For visible changes, include screenshots when possible.

The project owner reviews and merges each change manually. See [review and merge](docs/development/workflow.md#review-and-merge) for both contributor and owner-authored requests.

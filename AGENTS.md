# RunMyBox agent instructions

These instructions apply throughout the repository. RunMyBox aims to be a fully free, open-source server OS with a personal browser desktop. Protect user data, local operation and operator control in every proposal.

## Start each task

1. Read the request, [project status](README.md) and [documentation index](docs/README.md). Find the relevant [requirement IDs](docs/requirements.md) and [open questions](docs/open-questions.md).
2. Identify the authorized scope and inspect existing work before editing. Preserve other contributors' changes. Keep each task independently reviewable and identify any dependencies.
3. Work in the requester's language in conversation. Write repository content and UI text in English. Use concise, functional wording and explain consequential choices.

## Respect the current phase

Limit implementation to the task authorized by the project owner. Follow the [local UI quickstart](CONTRIBUTING.md#local-ui-quickstart) and [focused checks](CONTRIBUTING.md#focused-checks) for frontend work. Keep the [development plan](docs/development/plan.md), GitHub issues, milestones and dependencies consistent. A planned task or an issue without blockers does not authorize implementation, scaffolding, dependency installation or environment changes.

Respect the [technical direction](docs/technical-direction.md), the [desktop reference](docs/vision.md#desktop-reference) and the [RunMyBox license](LICENSE) (`AGPL-3.0-only`). Plan around Go, a Debian guest in Lima and a protected main branch. Keep unverified assumptions separate from decisions. Storage architecture and catalog format remain open.

Do not invent features, setup commands, compatibility claims or delivery commitments. References to other products describe intended experiences. Use the private source material only to derive general use cases. Keep personal details, organizations associated with individuals, private paths and identifying evidence out of the repository.

## Maintain the documentation

- Keep scenarios in the vision, confirmed outcomes in the requirements, unresolved choices and technical assumptions in open questions, and collaboration rules in the workflow.
- Preserve requirement IDs and existing references. Record changed scope only when explicitly agreed. If sources conflict, describe the conflict and its impact. Ask for a decision when the work depends on it.
- When a decision is made, update the affected requirements, questions, links and examples together. Keep the overview and index accurate. Link to the authoritative detail instead of copying it.
- For feasibility work, follow the [evidence rules](docs/development/workflow.md#technical-recommendations). Keep assumptions distinct from verified findings.

## Protect work and review authority

Keep each built-in app in its own module. Follow the [app boundaries](docs/technical-direction.md#app-boundaries) for shared desktop services and session recovery. Keep app-specific changes local and flag shared interface changes that affect parallel work.

Follow the [development workflow](docs/development/workflow.md). Use generated test data and protect live files. Do not remove worktrees on the strength of pull request status alone. Apply the [cleanup conditions](docs/development/workflow.md#worktree-cleanup) and retain anything uncertain.

Respect the delivery scope authorized for the task. Obtain explicit authorization before committing, pushing or opening pull requests. Use a separate branch and follow the [review policy](docs/development/workflow.md#review-and-merge) for every change to `main`. Leave the final merge to the owner. Never infer approval from completed work or successful checks.

## Finish each task

Check the full change for coverage, contradictions, unnecessary repetition, broken links and private information. Run the smallest relevant checks and expand them where risk warrants. State what changed, which files are affected and what remains unresolved.

Include [both required sections](docs/development/workflow.md#report-every-completed-change) in every completed task response and pull request.

- **How to test** gives short, reproducible steps and the expected outcome. Link an available preview for UI work.
- **Proof of Done** reports actual checks and results, including limitations. Supply screenshots for visible changes when possible.

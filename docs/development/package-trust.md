# Package trust and catalog updates

Decision record for [#31](https://github.com/Florian-Cullmann/runmybox/issues/31) · [APP-03, APP-05, APP-06](../requirements.md#applications-and-virtualization), [CORE-03, CORE-05](../requirements.md#project-principles-and-operating-context), [REVIEW-04](../requirements.md#contribution-and-development).

**Decision.** Only RunMyBox-reviewed packages qualify for one-click installation. Refreshing the catalog never changes installed apps or their permissions. Reject fully privileged containers from every source. This is a policy decision. No catalog was published.

## Who vouches for each version

| Source shown to the installer | How to establish origin | Required action |
| --- | --- | --- |
| RunMyBox reviewed | Verify the release against the RunMyBox trust root supplied with the system. The signed catalog binds the package revision to its contents and tested images. | Offer [one click](#installation-and-permissions) only after all checks pass. |
| Community | An administrator verifies the publisher's key independently before enabling the source. Verify its releases against that separate trust root. | Label the publisher and require explicit confirmation of each version and revision. A community signature confers no RunMyBox review. |
| Operator image | Record the chosen repository or local import, image digest and local definition. Show when publisher identity is unverified. | Require explicit confirmation of the exact image and definition for each version and revision. |

## What a package declares

Use the same records for all sources, including guided setup and text editing for custom images.

| Record | Required information |
| --- | --- |
| Origin and version | Source ID, publisher or unverified origin, stable package ID within that source, upstream version, immutable package revision and content digest. Changing an image or definition requires a new revision. |
| Services | For each service, list its role, registry and repository or local import, supported OS, architecture and variant where relevant, and image manifest digest per platform. Include the index digest for multi-platform images. |
| Settings and storage | Required inputs, defaults, secret references and their consumers. Identify private configuration, persistent data, disposable cache and selected folders separately. Give each mount a container destination, purpose, read-only or read/write scope and retention needs. |
| Access | Per service, declare the runtime identity, networks, listening addresses, ports and protocols, devices, capabilities and other host access. Explain why each is needed and distinguish optional features. |
| Upgrade evidence | Record tested source and target revisions, platform, data and configuration changes, compatibility with the previous version and the recovery procedure. Mark missing evidence as unknown. |

Give each installation a distinct ID. Bind its service identities and local grants to the source, revision, resolved settings and resource IDs. A matching name in another source conveys no rights.

A [digest](https://docs.docker.com/dhi/explore/security-concepts/digests/) identifies content. Verify its origin separately. Check the [platform entry](https://github.com/opencontainers/image-spec/blob/main/image-index.md) and every image against its digest before making changes. Never substitute a moved tag or a different architecture.

## Package and distribution design

Use a restricted Compose model with package metadata and a signed, versioned static index. Keep the serialized format and hosting provider open.

[Compose](https://docs.docker.com/compose/intro/compose-application-model/) describes services, networks and volumes. Store metadata adds origin, review evidence, input choices and the purpose of each grant. Under [Docker's trust model](https://docs.docker.com/compose/trust-model/), even `docker compose config` can read host files while loading a definition.

Accept only explicitly supported fields. Reject unknown keys, external includes, file reads, builds, host commands and ambient environment expansion before invoking any Compose tooling. Resolve typed inputs locally and compare the resulting services and access with the declarations. Reject discrepancies. Pass only validated operations to the [separate administrative helper](server-access.md#administration-and-confirmation). Never give the web service or apps [Docker daemon control](https://docs.docker.com/engine/security/).

Static files can travel through [release assets](https://docs.github.com/en/repositories/releasing-projects-on-github/about-releases), mirrors or offline media. Image registries supply prebuilt images separately. This avoids requiring a dedicated store service. A download location alone establishes neither publisher identity nor freshness.

## Catalog refresh and offline use

1. **Review upstream changes.** Track releases and changed image digests. A tool such as [Renovate](https://docs.renovatebot.com/modules/manager/docker-compose/) can propose changes. Before marking a revision reviewed, check the publisher's documented image source, permissions and migrations. Test installation, upgrade and recovery on each listed platform. Publish only tested combinations.
2. **Check daily by default.** Operators can disable scheduled checks and check manually at any time. Fetch each enabled source independently. Keep app upgrades separate.
3. **Verify before switching.** Stage the signed release separately. Check the source, authorized signatures, expiry, version sequence and the lengths and hashes of the index and package files. Reject older versions, changed contents under the same revision, mixed releases and incomplete downloads. Identical releases require no change. Atomically replace the local catalog only after all checks pass.
4. **Preserve the last verified copy.** On failure, show the source, last successful check and reason. With no verified copy, mark that source unavailable. A missing registry image blocks only operations that need it. Keep installed services, restarts and local administration independent of external hosts.

**Offline installation.** Require the complete previously verified package and every pinned image for this platform locally. Recheck their contents and current local grants. List missing artifacts without falling back to another source or tag. A local custom image still requires version confirmation.

If signed freshness metadata has expired, warn **before** installation that newer releases and revocations may be unknown. Permit those verified local artifacts while no revocation is known. Never accept a new release on expired evidence.

Persist verified revocations and the highest accepted catalog version per source across restarts. Block deployment of revoked revisions, flag affected installations and preserve their data. A stale copy must never undo a known revocation.

**Verification candidate.** [The Update Framework](https://theupdateframework.github.io/specification/latest/) specifies trusted roots, signed metadata, key rotation, version and expiry checks. Evaluate it for refreshes. The offline exception concerns reuse of previously verified artifacts outside refresh. It must never relax verification of incoming metadata.

## Installation and permissions

For every source, check the user's current installation rights, including group membership, on the server. Require a supported platform, matching images, complete settings, available resources and effective grants. Ask for missing choices first. Never broaden access to make setup succeed.

**One click** is available only for a verified RunMyBox revision that passes these checks without a new approval.

| Request | Policy |
| --- | --- |
| Private storage and isolated networking | Allow declared app-owned volumes and isolated service networks within the approved installation. No access to other apps or user files by default. |
| User data and [bind mounts](https://docs.docker.com/engine/storage/bind-mounts/) | An administrator selects a managed folder by ID and confirms the app, destination and mode. Grant only the selected subtree. Enforce read-only explicitly. Reject arbitrary host paths, parent traversal and host control sockets, even read-only. |
| [Secret inputs](https://docs.docker.com/compose/how-tos/use-secrets/) | Require an authorized local binding for each named secret and consuming service. Supply it privately at runtime. Keep values out of packages, reviews, logs and other services. Treat a new recipient as new access. |
| [Published ports](https://docs.docker.com/engine/network/port-publishing/) | Require an approved interface, port, protocol and audience. Check conflicts and operator policy for external exposure. Never default to every interface. |
| Host networking, individual devices or extra Linux capabilities | Elevated. Require separate, explicit administrator approval for each justified, bounded request. Identify the shared network scope, device and access mode, or named capability. Reject combinations that defeat isolation. |
| [Privileged mode](https://docs.docker.com/engine/containers/run/#runtime-privilege-and-linux-capabilities), unrestricted devices, raw disks or Docker socket | Prohibited for every source, including custom images. No administrator override. |

Apply the [access model](server-access.md#effective-rights) to every path. Installation rights convey no new data rights. Show the effective permissions before and after each change, affected services and consequences. Changes to grants require [administrator confirmation](server-access.md#administration-and-confirmation) bound to the action, installation, revision and policy. The helper rechecks authorization at execution. Cancellation or a stale approval leaves the service unchanged. Enforce [revocation](server-access.md#revocation) on running workloads too.

## Upgrades and recovery

Require an explicit upgrade decision for each changed image or definition. Show source, version, digest, access and data changes. Review changed permissions even when the version label is unchanged. For example, a new revision requesting write access to read-only media must wait for administrator confirmation. A digest mismatch always fails verification.

Preserve the previous images, definition and configuration. If data or configuration compatibility is unknown or may break, block the upgrade until a tested recovery procedure and a consistent, recoverable pre-upgrade copy are available. Include every affected persistent store. A [volume restore](https://docs.docker.com/engine/storage/volumes/#restore-volume-from-a-backup) alone cannot establish application compatibility.

Allow a direct rollback only with evidence that the old version can use the current data and configuration under current grants. Otherwise keep the changed data intact. Offer a separate recovery decision showing the restore point and later writes at risk. Require explicit confirmation before replacement. Never reset data automatically, including after a failed upgrade. Verify service health and stored contents before reporting recovery.

## Paper walkthrough

Assume an authorized installer and fictional, isolated resources. Apply each change independently. These examples describe the policy. The [isolated service tests](reference-services.md) cover specific runtime configurations.

### Jellyfin — changed image

Assume a reviewed [Jellyfin](https://jellyfin.org/docs/general/installation/container/) revision with private writable configuration and cache, approved read-only media and an approved local port. With all inputs present, allow one click. An unrelated folder stays inaccessible.

If the tag moves, keep the pinned image and reject substituted bytes. A newly reviewed digest still requires a separate upgrade. [Jellyfin 10.11.0](https://jellyfin.org/posts/jellyfin-release-10.11.0/) illustrates a migration requiring restoration to downgrade. Block that upgrade without a tested way back.

### Home Assistant — new host mount

Reject the privileged [Home Assistant Container example](https://www.home-assistant.io/installation/linux/). Consider a reduced definition with private configuration storage. Host networking and a specific radio device each need explicit administrator approval. The reduced [Home Assistant profile](reference-services.md#installation-and-access) covers onboarding only.

If a later revision adds a read-only host D-Bus socket mount, reject the mount even after network approval. Leave the prior installation unchanged.

### Pi-hole — offline installation

For [Pi-hole](https://docs.pi-hole.net/docker/) on an isolated network, check both TCP and UDP port 53, the web ports, private persistent storage and the [password secret](https://docs.pi-hole.net/docker/configuration/). A conflict blocks setup. Optional DHCP needs separate approval for `NET_ADMIN`.

Assume the internet is unavailable and freshness metadata has expired. With verified local artifacts and no known revocation, show the warning and permit installation. Repeat with a missing image, then with a known revocation and a complete cache. Block both attempts. Existing local services remain available.

### Source checks

Offer an invalid signature or an older catalog. The last verified release remains selected. Give a community package the same name as a reviewed app. It still requires version confirmation and its own grants. Change a custom image's digest without changing the tag. A new local revision and explicit confirmation are required.

## Remaining evidence

[Q-21 and Q-23](../open-questions.md#applications-and-virtualization) cover the remaining format and recovery choices. Test signature and key changes, interrupted refresh and cache persistence in [#34](https://github.com/Florian-Cullmann/runmybox/issues/34). The [Journal migration](app-upgrades.md) and [ARM64 service tests](reference-services.md) leave completed upgrades with real user workloads and other platforms open. A package review cannot guarantee what an app does with data it receives.

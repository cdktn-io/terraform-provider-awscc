# cdktn-io distribution of terraform-provider-awscc

This repository is [hashicorp/terraform-provider-awscc](https://github.com/hashicorp/terraform-provider-awscc)
plus a small set of patches, released under the registry address **`cdktn-io/awscc`** on the
Terraform and OpenTofu registries. It is a standalone repository (not a GitHub fork) so it has its
own Actions runs. Fixes are offered back upstream from a separate fork; the goal is for every
carried patch to disappear on a future upstream bump. Licence (MPL-2.0) and copyright headers are
upstream's and stay untouched.

Branch `cdktn/main` = an upstream release tag + the commits below, kept as a linear series so an
upstream bump is a rebase.

## Carried patches

| Commit title | Upstream status |
| --- | --- |
| generator: support list of list, treat "" string default as no default | issues [#3380](https://github.com/hashicorp/terraform-provider-awscc/issues/3380) (CodeBuild FilterGroups), [#3308](https://github.com/hashicorp/terraform-provider-awscc/issues/3308) (CloudFront `""` default): open, no upstream PR yet |
| Regenerate resources affected by the "" default change | generated output of the commit above |
| Lift suppressions: CloudFront Distribution, Cognito UserPool, CodeBuild Project | `all_schemas.hcl` edits + generated output; relies on `path_aware_attribute_names` (upstream [#3284](https://github.com/hashicorp/terraform-provider-awscc/pull/3284), merged) |
| Carry upstream PR #3309: path-aware translator for unknowns and List | [#3309](https://github.com/hashicorp/terraform-provider-awscc/pull/3309) open (head `bc4b7b2a`, identical to our copy); fixes issue [#3307](https://github.com/hashicorp/terraform-provider-awscc/issues/3307) |
| Lift suppression: EKS Nodegroup | `all_schemas.hcl` edit + generated output |

Distribution-only commits (never upstreamed): CI/release automation, registry address, this file.

Generated files (`internal/aws/**/*_gen.go`, `docs/`, `examples/**/import-by-*`,
`internal/provider/import_examples_gen.json`) are never hand-edited: the sources of truth are the
generator and `internal/provider/all_schemas.hcl`; regenerate with bigdiffer (offline, no AWS).

## Registry address and naming

- `main.go` serves `registry.terraform.io/cdktn-io/awscc`; the User-Agent and caller docs URL in
  `internal/provider/provider.go` point at the same address.
- `templates/index.md.tmpl` and the AWS/AWSCC guide show `source = "cdktn-io/awscc"`; other
  templates still link to upstream docs pages on purpose (same content, smaller diff).
- The Go module path stays `github.com/hashicorp/terraform-provider-awscc`. It is invisible to
  provider users (they install from the registry, not with `go install`), while renaming touches
  ~9,900 files and would conflict on every upstream rebase.
- Binary/archive names are `terraform-provider-awscc_*`, as the registries require.

## Version scheme (owner decision pending)

Tags must be plain semver for `~>` constraints to select them (`-cdktn.1` prereleases are skipped;
`+meta` build metadata is not accepted for registry tags). Options considered:

1. **Same `MAJOR.MINOR` as the upstream base, our own patch counter** (`v1.111.0`, re-release
   `v1.111.1`). Recommended: users and support can map a version to its upstream base at a glance,
   `~> 1.111` works, and upstream ships weekly minors and almost never patches. Cost: a
   `cdktn-io/awscc 1.111.1` may differ from a later `hashicorp/awscc 1.111.1`.
2. Patch offset (`v1.111.100`, `.101`, ...): no numeric overlap with upstream ever; uglier.
3. Own major (`v2.x`): fully decoupled, loses the upstream mapping and claims a breaking change.

## Upstream bump (example: v1.111.0 to v1.112.0)

```sh
git remote add upstream https://github.com/hashicorp/terraform-provider-awscc.git  # once
git fetch upstream --tags
gh pr view 3309 -R hashicorp/terraform-provider-awscc --json state  # merged: rebase drops it
git switch -c bump/v1.112.0 cdktn/main
git rebase --onto v1.112.0 v1.111.0
# Conflicts, per stopped commit:
#  - workflows upstream changed but we deleted:  git status --short | awk '/^DU/{print $2}' | xargs git rm
#  - generated files (*_gen.go, docs/, import_examples_gen.json): take either side, regenerate below
#  - all_schemas.hcl / generator code: resolve by hand (these are the real patches)
git rebase --continue
# Regenerate from the rebased overlay; a non-empty diff is folded into the matching regen commit.
make bigdiffer-reconcile          # offline; needs terraform + tfplugindocs on PATH (make tools)
git status --short
git commit -a --fixup=<sha-of-matching-regenerate-or-lift-commit>
GIT_SEQUENCE_EDITOR=: git rebase -i --autosquash v1.112.0
make bigdiffer-check && make bigdiffer-lint
go build -o /dev/null . && go test -short ./internal/generic/... ./internal/tools/... ./internal/provider/...
```

Update the patch table above, open a PR from `bump/v1.112.0`, then move `cdktn/main` to it
(`git push --force-with-lease origin bump/v1.112.0:cdktn/main`). Old release tags keep the
previous series reachable.

## Release

```sh
git switch cdktn/main && git pull --ff-only
git tag -a v1.112.0 -m "cdktn-io/awscc v1.112.0 (upstream v1.112.0 + carried patches)"
git push origin v1.112.0
```

`.github/workflows/release.yml` runs goreleaser for upstream's 14 platforms, signs `SHA256SUMS`
with the `cdktn-io` GPG key and publishes the GitHub release, which both registries ingest.

## First-publish checklist

1. Create `cdktn-io/terraform-provider-awscc` on GitHub as a normal public repository (not a fork);
   push `cdktn/main` and make it the default branch. Allow force-push to it for maintainers only
   (bumps are rebases).
2. Actions secrets: `GPG_PRIVATE_KEY` (armoured private key) and `PASSPHRASE`, the same key that
   signs `cdktn-io/cfncompat`. Default workflow token permission: read.
3. Confirm CI is green on `cdktn/main`, then push the first tag (see Release) and check the release
   has the zips, `_SHA256SUMS`, `_SHA256SUMS.sig` and `_manifest.json`.
4. Terraform registry: sign in to registry.terraform.io with GitHub, Publish, Provider, pick the
   `cdktn-io` organisation and this repository. Check the namespace signing key is the cfncompat
   key. The registry installs a webhook and ingests later releases automatically.
5. OpenTofu registry: open the **Submit new Provider** issue form on `opentofu/registry` in the
   browser (the form is the only accepted route, not the API or `gh`). Its single field is
   *Provider Repository* = `cdktn-io/terraform-provider-awscc`. No key submission is needed: the
   `cdktn-io` key is registered at namespace level (`keys/c/cdktn-io/provider-1787934948.asc`).
6. Smoke test with both CLIs: `required_providers { awscc = { source = "cdktn-io/awscc" } }`,
   then `terraform init` and `tofu init`, and `terraform providers schema -json` (no AWS calls).

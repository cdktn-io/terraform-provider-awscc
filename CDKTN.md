# cdktn-io distribution of terraform-provider-awscc

This repository is [hashicorp/terraform-provider-awscc](https://github.com/hashicorp/terraform-provider-awscc)
plus a small set of patches, released under the registry address **`cdktn-io/awscc`** on the
Terraform and OpenTofu registries. It is a standalone repository (not a GitHub fork) so it has its
own Actions runs. Fixes are offered back upstream from a separate fork; the goal is for every
carried patch to disappear on a future upstream bump. Licence (MPL-2.0) and copyright headers are
upstream's and stay untouched.

Branch `cdktn/main` = an upstream release tag + the commits below, kept as a linear series so an
upstream bump is a rebase. Current upstream base: **v1.112.0**.

## Carried patches

| Commit title | Upstream status |
| --- | --- |
| generator: support list of list, treat "" string default as no default | issues [#3380](https://github.com/hashicorp/terraform-provider-awscc/issues/3380) (CodeBuild FilterGroups), [#3308](https://github.com/hashicorp/terraform-provider-awscc/issues/3308) (CloudFront `""` default); PR [#3444](https://github.com/hashicorp/terraform-provider-awscc/pull/3444) open (list of lists + CodeBuild, bigdiffer only) |
| Regenerate resources affected by the "" default change | generated output of the commit above |
| Lift suppressions: CloudFront Distribution, Cognito UserPool, CodeBuild Project | `all_schemas.hcl` edits + generated output; relies on `path_aware_attribute_names` (upstream [#3284](https://github.com/hashicorp/terraform-provider-awscc/pull/3284), merged) |
| Carry upstream PR #3309: path-aware translator for unknowns and List | [#3309](https://github.com/hashicorp/terraform-provider-awscc/pull/3309) open (head `bc4b7b2a`, identical to our copy); fixes issue [#3307](https://github.com/hashicorp/terraform-provider-awscc/issues/3307) |
| Lift suppression: EKS Nodegroup | `all_schemas.hcl` edit + generated output |
| Lift suppression: SES ReceiptRule | `all_schemas.hcl` edit + generated output; `path_aware_attribute_names` for the IamRoleArn/IAMRoleARN collision, issue [#3280](https://github.com/hashicorp/terraform-provider-awscc/issues/3280); PR [#3445](https://github.com/hashicorp/terraform-provider-awscc/pull/3445) open |
| deps: pin aws-cloudformation-resource-schema-sdk-go to the merged reference-chain fix | issue [#1515](https://github.com/hashicorp/terraform-provider-awscc/issues/1515) (Logs Transformer part); fix is [aws-cloudformation-resource-schema-sdk-go#73](https://github.com/hashicorp/aws-cloudformation-resource-schema-sdk-go/pull/73), merged 2026-12-07, not yet released (latest v0.24.0); drop the pin once upstream requires a release containing it |
| Lift suppression: Logs Transformer | `all_schemas.hcl` edit + generated output, relies on the pin above |
| generic: leave JSON document attributes out of read-back reordering | issue [#509](https://github.com/hashicorp/terraform-provider-awscc/issues/509) (array reordering inside Normalized documents, a side effect of the [#3058](https://github.com/hashicorp/terraform-provider-awscc/issues/3058) fix); PR [#3446](https://github.com/hashicorp/terraform-provider-awscc/pull/3446) open |
| generator: json_string_properties emits named string properties as normalized JSON | issues [#402](https://github.com/hashicorp/terraform-provider-awscc/issues/402), [#398](https://github.com/hashicorp/terraform-provider-awscc/issues/398), [#509](https://github.com/hashicorp/terraform-provider-awscc/issues/509), [#1893](https://github.com/hashicorp/terraform-provider-awscc/issues/1893): no upstream PR yet; adds the `json_string_properties` row attribute |
| Emit IAM policy documents as normalized JSON | `all_schemas.hcl` edit + generated output of the commit above (IAM Role, Group, User, ManagedPolicy) |
| generic: do not report list elements with unknown values as duplicates | issue [#3442](https://github.com/hashicorp/terraform-provider-awscc/issues/3442), stopgap PR [#3443](https://github.com/hashicorp/terraform-provider-awscc/pull/3443): both open; root cause is `listvalidator.UniqueValues`: [terraform-plugin-framework-validators#359](https://github.com/hashicorp/terraform-plugin-framework-validators/issues/359) / PR [#360](https://github.com/hashicorp/terraform-plugin-framework-validators/pull/360), open |
| generic: remove undeclared read-only properties from Auto Scaling group updates | issue [#3440](https://github.com/hashicorp/terraform-provider-awscc/issues/3440), PR [#3447](https://github.com/hashicorp/terraform-provider-awscc/pull/3447) (SuspendedProcesses): open; the defect is AWS's handler, reported as [cloudformation-coverage-roadmap#2603](https://github.com/aws-cloudformation/cloudformation-coverage-roadmap/issues/2603) (open); drop the entry once fixed |
| generator: recursive_definitions_as_json for recursive CloudFormation definitions | issues [#95](https://github.com/hashicorp/terraform-provider-awscc/issues/95), [#2817](https://github.com/hashicorp/terraform-provider-awscc/issues/2817): open; our change is not filed upstream yet; complements open PR [#3227](https://github.com/hashicorp/terraform-provider-awscc/pull/3227) (WAFv2 depth-limited schemas) |
| Lift suppression: BedrockAgentCore GatewayTarget | `all_schemas.hcl` edit + generated output; needs the four commits around it |
| runtime: read an empty date-time string as null | issues [#1572](https://github.com/hashicorp/terraform-provider-awscc/issues/1572), [#2004](https://github.com/hashicorp/terraform-provider-awscc/issues/2004) (Bedrock Agent `PreparedAt: ""`): open, no upstream PR yet; no generated change |
| runtime: ShapedJSON, JSON strings whose left-out empty members are equal | goes upstream with recursive_definitions_as_json; like Normalized, kept as a string in the read-back prior (see the JSON document reordering row) |
| generator: derive a JSON shape for recursive definitions rendered as JSON | goes upstream with recursive_definitions_as_json |
| Regenerate BedrockAgentCore GatewayTarget with shaped JSON schemas | generated output of the commit above (GatewayTarget only) |
| Lift freeze: Lambda Function | issue [#3229](https://github.com/hashicorp/terraform-provider-awscc/issues/3229) (frozen 2026-07-01: `DurableConfig/KMSKeyArn` collides with `KmsKeyArn`): open; `all_schemas.hcl` edit (`path_aware_attribute_names`), refreshed schema JSON (adds `AcceleratorConfig`, `RuntimeConfig`) + generated output; drop it once upstream refreshes the schema |
| generic: match Cognito UserPool Schema entries by name, never remove them on update | issue [#1520](https://github.com/hashicorp/terraform-provider-awscc/issues/1520): open, our change is not filed upstream yet; open PR [#3417](https://github.com/hashicorp/terraform-provider-awscc/pull/3417) (unordered-list identity matching) does not reach this attribute; runtime only (`internal/generic/keyed_list_properties.go`, table keyed by CloudFormation type), no generated change |
| generic: send empty required lists and keep them on read | not filed upstream yet (found live on `awscc_ecs_cluster_capacity_provider_associations`, `default_capacity_provider_strategy = []`); runtime only (`internal/generic/translate.go`): a Required list or set goes out as `[]` and reads back as `[]`, optional ones are still left out and read as null; no generated change; verified live 2026-12-19 (Terraform 1.17.0 and OpenTofu 1.13.2): create with `[]`, empty second plan, `[]` to non-empty and back with empty plans, import and destroy; released 1.112.1 fails create and update with `required key [DefaultCapacityProviderStrategy] not found` |
| generator: generate maps of string, integer or boolean values as maps of strings | issue [#1530](https://github.com/hashicorp/terraform-provider-awscc/issues/1530) (StepFunctions StateMachine `DefinitionSubstitutions`, frozen since 2022-02-17), also [#1907](https://github.com/hashicorp/terraform-provider-awscc/issues/1907) (Bedrock Flow, lifted below): open, not filed upstream yet; bigdiffer only, every row, no generated change on its own |
| runtime: read a number or boolean into a string attribute as its string form | goes upstream with the generator commit above; before it, such a read panicked in `tftypes.NewValue`; no generated change |
| Lift freeze: StepFunctions StateMachine | issue [#1530](https://github.com/hashicorp/terraform-provider-awscc/issues/1530): open; `all_schemas.hcl` edit, refreshed schema JSON (adds `EncryptionConfiguration`, `StateMachineRevisionId`) + generated output; `definition_substitutions` stays a map of string; schema identical to the live us-east-1 registry after `Sanitize`; verified live 2026-12-22 with the StateMachine commits below, on Terraform 1.17.0 and OpenTofu 1.13.2: create with a customer-managed KMS key, executions, substitution, tag, tracing and encryption updates, state machine version, import and destroy; behaviour in "Known limits of lifted resources" |
| generic: plan the StateMachine revision id as unknown in every update | not filed upstream yet; runtime only (`internal/generic/revision_properties.go`, table keyed by CloudFormation type), no generated change |
| generic: leave out the KMS members when a StateMachine switches to the AWS owned key | not filed upstream yet; runtime only (`internal/generic/excluded_members.go`, table keyed by CloudFormation type), no generated change |
| generator: accept only bare scalar unions as maps of strings and describe their actual types | goes upstream with the generator commit above; changes one description in the StateMachine resource and data source |
| runtime: say that integers beyond 2^53 lose precision when read into a string | comment only; goes upstream with the runtime commit above |
| generic: keep the StateMachine definition template on read and send it with every update | not filed upstream yet; runtime only (`internal/generic/substituted_properties.go`, table keyed by CloudFormation type), no generated change |
| generic: fill in placeholders inside substituted values as Step Functions does | not filed upstream yet; runtime only (`internal/generic/substituted_properties.go`, table keyed by CloudFormation type), no generated change |
| generator: derive JSON shapes through oneOf and anyOf branches, with declared defaults | goes upstream with recursive_definitions_as_json; needed for `definition` of Bedrock Flow, where every node configuration is a `oneOf` branch; no generated change on its own (the GatewayTarget shapes stay the same) |
| Lift suppression: Bedrock Flow | issue [#1907](https://github.com/hashicorp/terraform-provider-awscc/issues/1907): open; `all_schemas.hcl` edit (`recursive_definitions_as_json`) + generated output; relies on both scalar-union generator commits above (`generate maps of string, integer or boolean values ...` and `accept only bare scalar unions ...`), without the second one `bigdiffer-check` fails; schema identical to the public [awscdk-service-spec](https://github.com/cdklabs/awscdk-service-spec) mirror of 2026-12-16 and to the live us-east-1 registry after `Sanitize`; verified live 2026-12-22 on Terraform 1.17.0 and OpenTofu 1.13.2: create with a Loop node, tag, definition and substitution updates, switches between `definition` and `definition_string`, import, data sources and destroy; behaviour in "Known limits of lifted resources" |
| generic: send one form of a Bedrock Flow definition in an update | not filed upstream yet; runtime only (`internal/generic/alternative_properties.go`, table keyed by CloudFormation type), no generated change; builds on the StateMachine runtime commits above |
| generic: plan the write-only forms of a Bedrock Flow definition as configured | not filed upstream yet; goes with the commit above; runtime only, no generated change |
| docs: add examples to the Bedrock Flow page | goes upstream with the lift; `templates/` and `examples/` sources + generated page |

Upstream statuses checked 2026-12-08. Upstream removed the legacy generators
(`internal/provider/generators/`, [#3438](https://github.com/hashicorp/terraform-provider-awscc/pull/3438),
merged 2026-12-04, after v1.112.0): on the bump that brings it in, carried commits keep only their
bigdiffer half.

The GatewayTarget series (recursive_definitions_as_json to its regenerate) was verified live on
2026-12-08 on the v1.111.0 series: create, empty second plan, in-place update, import, data source
and destroy, on Terraform 1.17.0 and OpenTofu 1.13.2. The v1.112.0 schema refresh left
`AWS::BedrockAgentCore::GatewayTarget` unchanged.

Distribution-only commits (never upstreamed): CI/release automation, registry address, this file.
Upstream's internal automation (`.release/`, `.teamcity/`, `META.d/`, its workflows) is deleted here.

Generated files (`internal/aws/**/*_gen.go`, `docs/`, `examples/**/import-by-*`,
`internal/provider/import_examples_gen.json`) are never hand-edited: the sources of truth are the
generator and `internal/provider/all_schemas.hcl`; regenerate with bigdiffer (offline, no AWS).

## Known limits of lifted resources

- `awscc_cognito_user_pool` `schema` (fixed by the keyed-list commit; verified live on 2026-12-08,
  Terraform 1.17.0 and OpenTofu 1.13.2: create, empty second plan, unrelated update, adding a custom
  attribute, import and destroy). Reads keep the configured entries in configured order and names
  (`dept` for the service's `custom:dept`) and drop the standard attributes the configuration does
  not list. Plans match entries by name. Updates never remove or change an entry, and send one
  appended `Schema` entry for a new custom attribute, which Cloud Control accepts. Chosen behaviour:
  - Changing or removing an existing custom attribute is a plan-time error, as the service allows
    neither. A newly listed standard attribute whose values differ from the pool's fails at apply.
  - Strict on outside changes: a custom attribute added outside Terraform makes every plan fail
    until `schema` lists it. It is not ignored, because the attribute can never be removed and a
    silent mismatch would hide that. Not tried live.
  - Permissive on standard attributes: leaving one out of `schema` is accepted, even one created
    with `required = true`, and the pool keeps it. terraform-provider-aws errors at apply here.
  - After an import, or after reordering `schema`, the plan shows one in-place update of `schema`
    that sends nothing to AWS.
  - The `dev:` prefix of developer-only attributes follows the AWS documentation; not tried live.
- `awscc_stepfunctions_state_machine` (verified live on 2026-12-22, Terraform 1.17.0 and OpenTofu
  1.13.2, unless noted):
  - `definition_string` with `definition_substitutions`: AWS returns the text with the `${name}`
    placeholders filled in, so every plan showed an update, also before the freeze was lifted. A read
    now keeps the configured template when, filled in, it equals the returned text. Any other
    returned text shows as a change, a difference in whitespace included.
  - A placeholder inside a substituted value is filled in too, as AWS does. Values that refer to each
    other without end are not compared: the returned text is shown (not tried live).
  - Every update sends a configured `definition_string`, so a changed substitution is applied in one
    run, with `-refresh=false` too.
  - The resource shows the template, the data source shows the filled-in text.
  - The first plan after an import shows one in-place update, as AWS returns neither the template nor
    the substitutions; it sends the same definition. The plan after it is empty.
  - `state_machine_revision_id` is planned as unknown in every update, because AWS makes a new
    revision in every Cloud Control update, even one that changes only a tag. So every update,
    a tag-only one included, replaces an `awscc_stepfunctions_state_machine_version` that refers to
    it, in the same run; the next plan is empty. A plan without changes keeps the id.
  - `encryption_configuration = { type = "AWS_OWNED_KEY" }` after a customer-managed key removes the
    key id and reuse period from the request, as AWS rejects them with that type.
  - Removing the whole `encryption_configuration` block changes nothing, as for every optional
    attribute that AWS also reports (fake Cloud Control server only). To go back to the AWS owned key,
    set the type.
  - Dropping only `version` from `definition_s3_location` changes nothing, and dropping it together
    with a new `key` sends the old version with that key (fake Cloud Control server only). Set the
    `version` of the new object.
- `awscc_bedrock_flow` (checked on 2026-12-22, Terraform 1.17.0 and OpenTofu 1.13.2). Live on both:
  create, tag-only update, a change inside a Loop node, changed substitutions (string, number and
  boolean), switches between `definition` and `definition_string`, and import with `definition`, each
  followed by an empty plan; both data sources; destroy. The nodes were Input, Loop, LoopInput,
  InlineCode, LoopController, Condition and Output, and no flow was invoked. Not tried live:
  `definition_s3_location`, a customer-managed KMS key, `test_alias_tags`, other node types, and the
  points marked "not live" below (fake Cloud Control server or code reading only).
  - `definition` is one JSON string with CloudFormation property names, because a Loop node holds a
    whole definition. The plan shows a change inside it, but the provider does not check its members.
  - Key order, whitespace, left-out empty lists and a left-out `MaxIterations` of 10 (its declared
    default) make no difference in a plan, inside a Loop node too. Everything else does: node order, a
    node without its `Configuration` against one with an empty one, or a number that AWS rounds (these
    three not live).
  - Always set `MaxIterations` on a LoopController: AWS does not apply the declared default. A create,
    or an update that sends the definition, without it fails with `The server encountered an internal
    error` (`GeneralServiceException`), and so does `aws bedrock-agent validate-flow-definition`.
  - Leave a member out instead of setting it to `null`: the provider sends the null, and every plan
    shows a change if AWS returns an empty list or a default for it (not live).
  - `definition_string`, `definition_s3_location` and `definition_substitutions` are write-only. AWS
    returns only `definition`, with the placeholders filled in, so a change made outside Terraform
    shows in the `definition` value but not as a planned change when one of them is configured (not
    live).
  - Every update sends the configured write-only attributes again. AWS accepts one form of the
    definition per request ([cdkd#6819](https://github.com/go-to-k/cdkd/issues/6819), measured live
    there for `DefinitionString`; `DefinitionS3Location` is inferred from the error message), so the
    update removes `Definition` from the model, and the plan shows `definition` as known after apply.
    Switching between the forms plans the one that is no longer set as null.
  - A new object behind an unchanged `definition_s3_location` is not seen: change `version` or `key`.
    Dropping `version` sends the location without it, for the latest object (not live).
  - Taking `definition_string` out of the configuration without a replacement sends nothing: the flow
    keeps its definition (not live).
  - After an import, a configured `definition_string` or `definition_s3_location` shows one in-place
    update that sends it (not live); a configured `definition` shows none.
  - `status`, `validations` and `updated_at` keep their old values through an update; the next
    refresh reads the new ones (seen live for `updated_at`). So a postcondition on them can pass
    after an update that breaks the flow, and `replace_triggered_by` on `updated_at` never fires:
    use the whole resource or `definition`.
  - Removing `customer_encryption_key_arn` or `description` changes nothing. Going back to the AWS
    owned key needs a replacement of the flow, for example with `-replace` (not live).

## Registry address and naming

- `main.go` serves `registry.terraform.io/cdktn-io/awscc`; the User-Agent and caller docs URL in
  `internal/provider/provider.go` point at the same address.
- The User-Agent's APN partner name is `cdktn-io`, not `HashiCorp`, so AWS does not attribute
  traffic from these builds to HashiCorp.
- `templates/index.md.tmpl` and the AWS/AWSCC guide show `source = "cdktn-io/awscc"`; other
  templates still link to upstream docs pages on purpose (same content, smaller diff).
- The Go module path stays `github.com/hashicorp/terraform-provider-awscc`. It is invisible to
  provider users (they install from the registry, not with `go install`), while renaming touches
  ~9,900 files and would conflict on every upstream rebase.
- Binary/archive names are `terraform-provider-awscc_*`, as the registries require.

## Version scheme

Tags are plain semver, because `~>` constraints skip prereleases (`-cdktn.1`) and the registries
reject `+meta` build metadata. A release keeps the `MAJOR.MINOR` of its upstream base and uses our
own patch counter: the first release on upstream `v1.111.0` is `v1.111.0`, a re-release on the same
base is `v1.111.1`. A version therefore maps to its upstream base at a glance and `~> 1.111` works.
Upstream ships weekly minors and almost never patches, but a `cdktn-io/awscc 1.111.1` is not the
same code as a `hashicorp/awscc 1.111.1`, should one appear.

## Upstream bump (example: v1.111.0 to v1.112.0)

```sh
# Once. Our release tags reuse upstream's names (v1.111.0 is ours), so upstream's tags are
# fetched into refs/upstream-tags/ and never into refs/tags/.
git remote add upstream https://github.com/hashicorp/terraform-provider-awscc.git
git config remote.upstream.tagOpt --no-tags
git config --add remote.upstream.fetch '+refs/tags/*:refs/upstream-tags/*'
git fetch upstream
gh pr view 3309 -R hashicorp/terraform-provider-awscc --json state  # merged: rebase drops it
git switch -c bump/v1.112.0 cdktn/main
git rebase --onto upstream-tags/v1.112.0 upstream-tags/v1.111.0
# Conflicts, per stopped commit:
#  - files upstream changed but we deleted (workflows, .release/, .teamcity/, META.d/):  git status --short | awk '/^UD/{print $2}' | xargs git rm
#  - generated files (*_gen.go, docs/, import_examples_gen.json): take either side, regenerate below
#  - all_schemas.hcl / generator code: resolve by hand (these are the real patches)
git rebase --continue
# Regenerate from the rebased overlay; a non-empty diff is folded into the matching regen commit.
make bigdiffer-reconcile          # offline; needs terraform + tfplugindocs on PATH (make tools)
git status --short
git commit -a --fixup=<sha-of-matching-regenerate-or-lift-commit>
GIT_SEQUENCE_EDITOR=: git rebase -i --autosquash upstream-tags/v1.112.0
make bigdiffer-check && make bigdiffer-lint
go build -o /dev/null . && go test -short ./internal/generic/... ./internal/tools/... ./internal/provider/...
```

Update the patch table above, open a PR from `bump/v1.112.0`, then move `cdktn/main` to it
(`git push --force-with-lease origin bump/v1.112.0:cdktn/main`). Old release tags keep the
previous series reachable.

## Release

```sh
# After a bump cdktn/main was force-moved, so a pull cannot fast-forward: reset to it instead.
git fetch origin && git switch cdktn/main && git reset --hard origin/cdktn/main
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

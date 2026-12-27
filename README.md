# MCP Check

[![CI](https://github.com/agent-x-hub/mcp-check/actions/workflows/ci.yml/badge.svg)](https://github.com/agent-x-hub/mcp-check/actions/workflows/ci.yml)

Catch a removed MCP tool or a newly required argument **before a release**. Check two JSON files offline, or read a Streamable HTTP server's tool list. You can also run paired tool-choice experiments against a local model.

Go 1.23+ · standard library only · no API key · no telemetry · no `tools/call`

## Try a regression in one minute

```sh
git clone https://github.com/agent-x-hub/mcp-check.git
cd mcp-check
go build -o mcp-check ./cmd/mcp-check
./mcp-check check -base testdata/base.json testdata/compatible.json
./mcp-check check -base testdata/base.json testdata/breaking.json
```

The second check exits 1. The `lookup` tool now requires `language`, so clients passing only `id` would fail. The JSON output includes `"kind": "required_added"` and `"parameter": "language"`.

Install the tagged CLI with `go install github.com/agent-x-hub/mcp-check/cmd/mcp-check@v0.1.0`.

## Compare production and staging

```sh
mcp-check snapshot https://agent-store.me/mcp > approved.json
mcp-check check -base approved.json -max-tokens 4000 http://127.0.0.1:8789/mcp
```

Use endpoints you trust. The CLI accepts HTTPS or loopback HTTP, refuses redirects and URL credentials, and reads at most ten pages (1 MiB each). A snapshot is a complete `{"tools":[…]}` object. Keep private schemas out of public repos. Check the snapshot command's exit status before replacing an approved file.

- Exit **0** passes the configured checks.
- Exit **1** signals an empty catalog, a budget breach or a potential breaking change. Default checks flag tool or top-level parameter removals, new required inputs and changed declared input types. Type widening can also trigger a review.
- Exit **2** indicates missing input, discovery failure or invalid data.
- `-strict` also blocks description, annotation, output schema and other contract changes. Nested edits are flagged for review, without a full JSON Schema compatibility proof. The token estimate is the sum of rounded-up JSON byte counts divided by four, plus 12 per tool. It is a budget heuristic.

## GitHub Action

On a Linux runner with Go 1.23+, compare an approved file from the base branch with a candidate file in the pull request. Keep the baseline independent of the proposed edits.

```yaml
name: MCP checks
on: pull_request
permissions:
  contents: read
jobs:
  contract:
    runs-on: ubuntu-latest
    steps:
      - uses: actions/checkout@v4
        with:
          persist-credentials: false
      - uses: actions/checkout@v4
        with:
          ref: ${{ github.event.pull_request.base.sha }}
          path: approved
          persist-credentials: false
      - uses: agent-x-hub/mcp-check@v0.1.0
        with:
          baseline: approved/tools.json
          current: tools.json
          max-tokens: '4000'
```

The Action builds from its own source and compares local files only. Pin actions to reviewed commit SHAs for protected workflows.

## Compare two tools with a local model

```sh
mcp-check bench -model YOUR_MODEL_ID \
  -endpoint http://127.0.0.1:1234/v1/chat/completions \
  suites/discovery.json > result.json
```

Run manually. Use a local OpenAI-compatible server that returns the requested model ID and supports native tool calls. Review the endpoints before running a suite. The model receives task text and the two chosen tool definitions. To repeat with frozen inputs, save the two full catalogs in suite order as `0.json` and `1.json` and add `-snapshots DIR` before the suite path. Check the URLs and the fingerprints when comparing runs. A local file's provenance is the caller's responsibility.

Each suite gives both tools the same four bilingual discovery or storefront tasks plus two unrelated tasks. One tool per endpoint is offered twice per prompt with reversed order. If either response is invalid the entire pair is excluded. The JSON contains per-trial outcomes, no generated argument values. `A` and `B` refer to suite order.

- `picks[i] / valid` measures first choice on in-scope tasks. Explicit `NO_TOOL` counts in the denominator. `inputs` counts nonempty strings for the configured key only.
- `switches` counts in-scope pairs with different decisions. `false_calls / negative_valid` measures tool choices on unrelated tasks. Never divide by zero. Exit 1 with partial JSON means a task group had no valid pairs.
- No execution, answer quality, live usage or market share is measured. Small samples and model settings matter. Our own [Agent Store](https://agent-store.me) participates in the discovery suite. Review the [measurements](https://agent-seo.me/#experiments) and rerun with your own candidates.

Run `go test -race ./...` for offline tests. Issues with minimal, sanitized snapshots are welcome.

## 中文快速入门

用 `snapshot` 保存已审核的工具清单，用 `check -base` 对比待发布版本。默认会拦截工具删除、新增必填参数等可能影响调用的变更。开启 `-strict` 可要求复核所有变化。GitHub Action 只读取本地文件。模型对比用 `bench` 手动运行，工具不执行，缺少有效样本的指标不能填成 0%。

MIT licensed.

# MCP Check

[English (EN)](README.md) · **简体中文**

[![CI](https://github.com/agent-x-hub/mcp-check/actions/workflows/ci.yml/badge.svg)](https://github.com/agent-x-hub/mcp-check/actions/workflows/ci.yml)

在发布前检查 MCP 工具是否被删除、参数是否变为必填。你可以离线比较两份 JSON 文件，也可以读取支持 Streamable HTTP 的服务器工具清单。还可以用本地模型对比两个同类工具，看看模型在相同任务下会选哪一个。

Go 1.23+ · 仅使用标准库 · 无需 API 密钥 · 不收集遥测数据 · 不执行 `tools/call`

## 一分钟体验发布前检查

```sh
git clone https://github.com/agent-x-hub/mcp-check.git
cd mcp-check
go build -o mcp-check ./cmd/mcp-check
./mcp-check check -base testdata/base.json testdata/compatible.json
./mcp-check check -base testdata/base.json testdata/breaking.json
```

第二次检查会返回退出码 1。新版 `lookup` 要求传入 `language`，只传 `id` 的旧客户端会调用失败。JSON 报告中会显示 `"kind": "required_added"` 和 `"parameter": "language"`。

安装指定版本可运行 `go install github.com/agent-x-hub/mcp-check/cmd/mcp-check@v0.1.0`。

## 比较正式环境和预发布环境

```sh
mcp-check snapshot https://agent-store.me/mcp > approved.json
mcp-check check -base approved.json -max-tokens 4000 http://127.0.0.1:8789/mcp
```

请只检查你信任的端点。CLI 支持 HTTPS 和本机回环地址上的 HTTP，拒绝重定向及包含凭据的 URL。最多读取 10 页，每页上限为 1 MiB。快照必须是完整的 `{"tools":[…]}` 对象。请勿把私有工具定义提交到公开仓库。替换已审核的基准文件前，先确认快照命令成功退出。

- **退出码 0** 表示通过了已配置的检查。
- **退出码 1** 表示清单为空、超过预算或存在潜在的不兼容变更。默认检查工具删除、顶层参数删除、新增必填参数和输入类型变化。放宽类型限制也可能触发复核。
- **退出码 2** 表示缺少输入、读取工具清单失败或数据无效。
- 启用 `-strict` 后，描述、注解、输出结构等变化也会阻止检查通过。嵌套字段变化需要人工复核，检查结果无法证明完整的 JSON Schema 兼容性。每个工具的 Token 估算值为 JSON 字节数除以 4 后向上取整，再加 12，仅用于预算。

## GitHub Action

在安装了 Go 1.23 或更高版本的 Linux 运行器上，可以将拉取请求中的候选文件与目标分支上已审核的文件对比。示例从目标分支单独读取基准，避免同一个拉取请求同时改动基准和候选文件。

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

Action 从自身源码构建，只比较本地文件。对于受保护的工作流，建议将各个 Action 固定到已审核的提交 SHA。

## 用本地模型对比两个工具

```sh
mcp-check bench -model YOUR_MODEL_ID \
  -endpoint http://127.0.0.1:1234/v1/chat/completions \
  suites/discovery.json > result.json
```

在仓库根目录手动运行上述命令。将 `YOUR_MODEL_ID` 替换为模型标识，并填写本机推理服务地址。服务需要兼容 OpenAI 接口、支持原生工具调用，且返回的模型标识须与请求一致。运行前请核对测试集中的端点。模型会收到任务文本和两个候选工具的定义。

如需固定输入，按测试集中的候选顺序把两份完整清单保存为 `0.json` 和 `1.json`，并在测试集路径之前添加 `-snapshots DIR`。使用本地文件时，请自行核实文件来源。比较不同批次前，先核对端点地址和快照指纹。

[MCP 搜索](suites/discovery.json)和[网店页面检测](suites/storefront.json)两套测试各含四道中英文任务和两道无关题。每个端点选一个工具，每题交换候选顺序测两次。任一回答无效，整对结果都会被排除。JSON 记录逐次选择结果，不保存模型生成的参数值。`A` 和 `B` 对应测试集中的候选顺序。

- `picks[i] / valid` 表示相关任务中该工具的首选率。明确返回 `NO_TOOL` 的回答计入分母。`inputs` 只统计指定字段为非空字符串的次数。
- `switches` 统计相关任务中换序后选择发生变化的题数。`false_calls / negative_valid` 表示无关题的误选率。分母为零时不计算比率。若命令返回退出码 1 并输出部分 JSON，说明至少一组任务没有有效的成对结果。
- 实验仅测量工具选择，不执行工具，也无法据此判断回答质量、线上使用率或市场份额。样本量和模型设置都会影响结果。我们自己的 [Agent Store](https://agent-store.me) 也参与了搜索对比。你可以查看[实测结果](https://agent-seo.me/#experiments)，或换成自己的候选工具复测。

运行 `go test -race ./...` 可执行离线测试。欢迎提交 Issue，并附上已脱敏的最小复现快照。

## 许可证

[MIT](LICENSE)

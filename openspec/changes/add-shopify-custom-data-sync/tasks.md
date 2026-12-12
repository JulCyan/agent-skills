# 任务与验收

## 0. 设计

- [x] 确定 plan/apply/readback、平台筛选和并发保护的范围。
- [x] 核对固定 2026-10 的 definitions、metaobject fields patch 与非 CAS 边界。
- [x] proposal/design/specs/tasks 与实现细化保持一致。

## 1. 安装单元与输入

- [x] 先运行第四个 Skill discovery/copy-install 断言，观察 Skill 缺失导致 RED。
- [x] 自包含 wrapper、Go module、help/doctor、结构化结果与退出码。
- [x] 严格 JSON、精确数值与 wire codec；重复键、未知字段、null、非法类型拒绝。
- [x] 显式店铺选择、all 冻结、类型/身份/definition、重复目标与缺失策略检查。

## 2. 通用计划与 Shopify adapter

- [x] literal/source-copy、源身份与快照冻结、全目标预检、no-op。
- [x] 10 个 GraphQL operation 通过 Shopify 2026-10 schema validator。
- [x] metafieldsSet：digest 更新/显式 null 创建、单项 mutation 和 10 MiB payload 限制。
- [x] metaobject fields patch：未选字段保留、required、DRAFT 创建、既有 status 不写。
- [x] kind/GID/逐店 override 校验、身份漂移、版本检查、拒绝 redirect、token 不回显。
- [x] 元对象竞态演练与 require-cas 阻断；不把回读成功当成 CAS。

## 3. 引用、recipe 与执行

- [x] 逐店 reference 与 variant 映射，definition/list 约束、DAG、创建后绑定。
- [x] 跨店 GID、错误种类、不唯一、缺失引用、循环依赖的负向测试。
- [x] 软件 recipe：channel/platform、Windows-only、不同版本规则、URL 非文件名部分保留。
- [x] plan/preview/hash/身份绑定；snapshot 禁止执行；CLI 不接受运行期范围扩大。
- [x] 多店 worker、失败停新任务、收集在途结果、partial/noop/mismatch。

## 4. 证据与恢复

- [x] intent/checkpoint、锁、冷启动拒绝重放、原子落盘、owner-only 权限与 symlink/hash 检查。
- [x] 注入 intent/accepted 后落盘失败、遗留锁、transport unknown、回读不符与取消。
- [x] inspect 离线、readback 独立 OBSERVED_MATCH；保留 accepted 与历史 unknown 归因。
- [x] reconcile 保留旧 scope/desired/source，阻断已验证后的人工修改。
- [x] restore 拒绝创建、缺 before/after、unknown、后续改动、引用 definition/list 不兼容。
- [x] 安全复核并修正 locator 种类、override、restore unknown 和引用验证遗漏。

## 5. 本地交付验收

- [x] 精简 SKILL、UI metadata、三个 references 与合成混合数据/recipe/snapshot。
- [x] 外部 cwd 直接复制安装：mixed plan/inspect 成功，snapshot execute 被阻断。
- [x] tracked snapshot npx copy-install、launcher 缺依赖/argv/exit、Skill validator。
- [x] 全仓 npm test、最新 Go race/vet、敏感信息与 diff 检查。
- [x] 最终安全复核闭环（包含 CLI 范围与 snapshot 边界）。
- [x] 记录实际验证结果，整理为独立实现提交。

## 6. 本次 GitHub 交付

- [x] 提交 Draft PR。
- [x] 验证公开 feature ref 包含 Skill，从 GitHub copy-install 后做离线演练。
- [x] 检查 PR 合并能力与 CI，修复本次引入的问题。

## 7. 评审修正

- [x] 拒绝有阻断项的回读，核对写入和回读 ID，禁止错误引用及恢复时重新绑定。
- [x] 跨店复制仅保存所选源字段，保留目标侧漂移检查。
- [x] 拒绝店铺 ID 与 all 冲突和清单键名大小写歧义。
- [x] 离线示例展示字段差异，区分缺少环境变量、计划阻断和执行后恢复。

## 独立验收项

- [ ] 明确授权身份、店铺、资源后做真实单店/多店 Admin readback 验收。
- [ ] 对实际前台业务做展示验收。
- [ ] 发布二进制及消费项目安装验收。

## 评审验证（2026-12-12）

- 用合成数据复现了不完整计划误报成功、写入与回读 ID 不一致时继续写引用、保存未选源字段及输入歧义。对应回归测试通过。
- `npm test`、本模块 `go test -race ./...`、`go vet ./...`、Skill 校验、变更文件公开扫描和 `git diff --cached --check` 通过。
- 在临时项目按 Skill 示例验证离线差异、双店混合计划、单平台版本更新、源字段复制，以及匹配、不匹配和阻断三种回读结果。未访问真实店铺。

## 验证记录（2026-12-11）

- 设计阶段：OpenSpec strict、公开扫描、JSON/链接与 diff 校验通过；设计 commit 保留。
- 实施 RED：发现安装测试在 Skill 不存在时失败；输入/执行器测试在实现缺失时失败。
- `go test ./...`：当前 codec、planner、Shopify fake HTTP、runner、recovery 与故障测试通过。
- `go test -race ./...`、`go vet ./...`：最终实现通过（含恢复、取消、逐店映射与 page scope alternatives）。
- Shopify `validate.mjs --api admin --version 2026-10`：10 个 operation 校验通过，resolvedVersion=2026-10。
- 外部 cwd direct copy：计划包含两类资源、inspect hash 一致、snapshot execute exit 3。
- 未调用真实 Shopify；本地执行回读使用 fake adapter，不宣称真实店铺或 Live 验收。

- `npm test`：42 项 Node 测试、4 个 Go module、4 个 shell 入口和 4 个 OpenSpec change 全部通过。
  首轮两处旧安装断言固定为三个 Skill，已更新并完整重跑通过。
- `quick_validate.py skills/shopify-custom-data-sync`：通过。
- 带运行时私有 denylist 的公开扫描、4 个 JSON fixtures、相对文档链接、staged diff 检查：通过。
- 实施取舍：每个 mutation 一项，优先清晰的 intent/accepted/readback 归因；不作性能声明。

## GitHub 验收记录（2026-12-11）

- 以 GitHub 用户 JulCyan 推送 `codex/custom-data-sync`，创建 [Draft PR #6](https://github.com/JulCyan/agent-skills/pull/6)，目标 `main`；未 merge。
- GitHub 安装验证对应实现提交 `60f1bf82e8dcb2c25bfe1b35628e74875f82359c`；安装前后
  `ls-remote` 均确认任务分支保持该提交。
- 实际命令：`npx --yes skills@1.5.21 add 'https://github.com/JulCyan/agent-skills#codex/custom-data-sync' --skill shopify-custom-data-sync --copy --agent codex --yes`。
- 在可再生临时 consumer 安装，不修改真实消费项目或全局 Skills。锁记录 sourceType=github，
  `verify-installed-skill` 为 MATCH；安装内容 hash 为
  `514a799df68589c5f0165f4c740422a3d6ea7abc7909541ea52d04b0592037cf`。
- 外部 cwd 混合双店 plan 产生 4 个 operation；inspect hash 一致；snapshot execute 返回
  BLOCKED/exit 3；Windows-only recipe 仅更改指定文件名版本，目录/query/fragment 保留。
- 初次尝试 `tree/<commit-sha>` 被 Skills CLI 的 branch clone 机制拒绝；已按工具实际支持的
  fragment branch ref 验证，不宣称该 CLI 能直接按原始 commit SHA 安装。
- PR mergeability 检查无冲突；实现提交的 [CI #16](https://github.com/JulCyan/agent-skills/actions/runs/48758068312)
  已 completed/success（Ubuntu、Go 1.25.1、完整 npm test）。
- 以上记录仅对应所列提交。

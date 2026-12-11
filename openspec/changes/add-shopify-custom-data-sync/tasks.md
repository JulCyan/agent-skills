# 任务与验收

唯一任务状态源。第一版同时交付 metafields 与 metaobjects。
本次授权覆盖开发、本地测试验收、任务分支 push、GitHub 临时安装与 Draft PR；
不含真实 Shopify 数据访问/写入、主线 merge、Release 或真实消费项目 rollout。

## 0. 设计

- [x] 对照旧工具的 plan/apply/readback、平台选择、CAS，完成第一版范围与合同。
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

- [ ] push 本任务分支，创建中文 Draft PR 并关联聊天。
- [ ] 验证公开 feature ref 包含 Skill，从 GitHub copy-install 后做离线演练。
- [ ] 检查 PR 合并能力与 CI，修复本次引入的问题。

## 7. 不属于本轮授权的证据

- [ ] 明确授权身份、店铺、资源后做真实单店/多店 Admin readback 验收。
- [ ] 对实际前台业务做展示验收。
- [ ] 主线 merge、binary Release 与真实消费项目 rollout 分别授权和验收。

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
- 最终安全复核：输入/身份、网络凭据边界、unknown/锁、恢复及 CLI 范围无新增阻断问题。
- 实施取舍：每个 mutation 一项，优先清晰的 intent/accepted/readback 归因；不作性能声明。

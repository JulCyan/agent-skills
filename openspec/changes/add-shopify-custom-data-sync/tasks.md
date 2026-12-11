# 任务与验收

唯一任务状态源。当前为设计交付；未勾选项属于后续实现，不因规格文件齐全而视为完成。
第一版必须同时通过 metafields 与 metaobjects 验收。

## 0. 设计阶段

- [x] 对照旧工具的 plan/apply/readback、平台筛选和 compareDigest 行为。
- [x] 确定第一版同时覆盖两类数据，明确 definitions 的只读范围。
- [x] 核对 2026-10 API 的批次上限、CAS、元对象部分更新与可见性差异。
- [x] 编写 proposal、design、可测试 requirements 和实施任务。
- [x] 完成设计交叉检查、OpenSpec strict、公开扫描和 diff 验证并记录结果。

## 1. 安装单元与输入模型

- [ ] RED：增加第四个 Skill 的 discovery/copy-install/外部 cwd 断言，确认缺失实现时失败。
- [ ] 建立自包含 wrapper、Go module、help/doctor、JSON result envelope；验证缺 Go/setup、
  argv/exit 透传、外部 cwd 与无凭据文件访问。
- [ ] 实现严格 stores/input schema、精确数值 codec 和类型能力表；先测未知字段、重复 key、
  精度、null/空值、重复目标、路径基准、显式 stores/all 冻结，再实现并验证 GREEN。

## 2. 通用计划与两个资源 adapter

- [ ] 先用 fake adapter 实现显式值和 source-copy；测试 source snapshot 冻结、全目标预检、
  no-op、缺失记录策略、definition 不兼容和 app-owned/reserved 拒绝。
- [ ] 编写并以 Shopify 对应工具验证固定 2026-10 GraphQL 查询/mutation，保留校验结果；
  不执行真实店铺调用。测试实际 API 版本不符、鉴权缺失、identity 漂移和禁止跨源重定向。
- [ ] 实现 metafieldsSet adapter，验证 digest 更新、显式 null 创建、25 项/10 MB 分批、
  Shopify userErrors、冲突失败与真实 HTTP 被 fake 测试完全隔离。
- [ ] 实现 metaobjectUpsert fields patch；验证未选字段保留、required fields、创建 DRAFT、
  既有 status 不写、即时漂移检查，以及 require-cas 阻断。
- [ ] 为元对象读写间的竞态窗口建立演练，验证结果/文档不把成功回读升级为 CAS 保障。

## 3. 引用、业务 recipe 与多店执行

- [ ] 用非软件数据测试逐店 locator、variant 显式映射、reference validation；先测跨店 GID、
  不唯一匹配、缺失 ref 和循环依赖失败，再实现 DAG 与创建后绑定。
- [ ] 用合成配置实现软件 recipe，验证不同 channel/版本规则、Windows-only、精确捕获、
  URL 目录/query/fragment 保留及 recipe 无独立写入路径。
- [ ] 实现 plan/preview/execute hash 与身份绑定；测试执行参数不能扩大范围、snapshot
  不可执行、预览非授权、参数变更须新计划。
- [ ] 实现逐批即时回读和跨店 worker；测试全量预检任一失败零写入、失败停新任务、
  在途请求结果收集、部分成功、no-op、错误码与结构化结果。

## 4. 记录、复验与恢复

- [ ] 先注入写前/写后进程中断和落盘错误，再实现 intent/checkpoint、run 锁、拒绝重放、
  private artifact 权限、完整性校验及 path/symlink 拒绝。
- [ ] 实现离线 inspect 与独立 readback；验证 OBSERVED_MATCH 与写入归因分离，
  stdout JSON 不混诊断，输出不含 token 或原始 HTTP 敏感报文。
- [ ] 实现 reconcile plan 恢复和 restore-from；验证源快照冻结、后续人工修改、创建项、UNKNOWN、缺 before
  会阻断，且反向计划本身零写入、不能自动执行。

## 5. 文档和发布前本地验收

- [ ] 编写精简 SKILL.md、UI metadata、三个 references 和合成示例；描述只覆盖实际能力。
- [ ] 从干净 tracked snapshot 验证 npx skills 发现/copy-install；移出 provider cwd 后验证
  混合 plan/inspect 与缺依赖路径，运行 skill-creator validator。
- [ ] 运行所有相关 Go tests、go vet、race、launcher/安装/敏感信息测试及仓库 npm test；
  对实际变更记录结果，不将旧工具测试算作新实现验收。
- [ ] 对非软件字段、FAQ 元对象、引用依赖和软件 recipe 做完整行为复核；修复后验证。
- [ ] 在 OpenSpec 内记录最终变更、验证与限制，形成一个可独立评审的实现 commit。

## 6. 独立授权的后续证据

- [ ] 取得具体身份、店铺、资源范围的授权后做单店再多店 Admin readback 验收。
- [ ] 对需要展示的业务另做前台验收，不以 API 一致代替页面展示。
- [ ] 在明确 Git 目标授权后 push/PR/merge，并验证公开引用真实包含 Skill。
- [ ] 验证从 GitHub 安装；binary Release 与消费项目 rollout 分别取得授权并验收。

本轮不执行以上远端操作；它们不阻止设计交付，也不能提前勾选。

## 设计验证记录：2026-12-11

- `npm run test:openspec`：4 个 change 全部通过 strict 校验。
- `npm run scan:public`：工作树、index 与 Git metadata 扫描通过；运行时追加来源项目
  标识的禁止清单，未将其内容写入公开文件。
- Python JSON 解析与相对链接检查：2 个 JSON 示例有效，所有本地链接可解析。
- `git diff --cached --check`：通过。
- 设计复核覆盖混合资源、源快照、引用依赖、元对象部分更新、非 CAS 限制、并发 partial、
  unknown、人工后续修改与反向计划。补齐显式 reconcile 入口，避免恢复时意外采用新源值。
- Skill validator、copy-install、新 Go executor tests、GraphQL schema validation：未运行，
  原因是本轮只新增 OpenSpec，尚无产品 Skill、执行器或生成的 GraphQL 操作。
- Shopify 远端读写、Git push/merge、Release、消费安装：未运行，本轮不在此操作范围。

OpenSpec 的 planning artifacts 齐全只表示设计可评审；以上实施任务仍未完成。

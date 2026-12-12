# Shopify Custom Data Sync 设计

状态：第一版实现；同时包含 metafields 与 metaobjects。本文记录最终实现合同；
实际完成与验收状态仅维护于 [tasks.md](tasks.md)。

## 1. 产品与分层

产品名保持 `shopify-custom-data-sync`，由本仓库独立维护。它面向 Shopify Custom Data
的审计和单向同步；不承担整个店铺的数据复制。第一版 description 只声明已实现的
metafield values、metaobject entries 与 definition 兼容审计，不宣称能同步 definitions。

产品分为三个部分。

1. **Skill**：理解请求，确认商家已授权的身份/店铺/资源范围，准备输入，解释差异与结果。
2. **Go CLI**：确定地解析、校验、计划、执行、回读和保存运行记录。
3. **Recipe**：将业务参数转成通用数据意图，复用同一执行链；不拥有独立写入通道。

核心对象为 ResourceRef、FieldValue、DesiredChange、PlannedOperation、RunReceipt。
`channel / platform / version` 只属于软件 recipe；核心 plan 不再以目标版本号为主键。

## 2. 第一版能力边界

| 对象 | 定位与动作 | 边界 |
| --- | --- | --- |
| Metafield value | owner + namespace + key；更新、noop、显式创建 | 不删字段，不改已有字段类型 |
| Metaobject entry | type + handle；只更新选定 fields，显式创建 | 不替换整个对象，不改 handle/status/模板配置 |
| Definition | 读取 type、validation、ownership、access/capabilities | 不自动创建/更新/删除 |
| Reference | 转为目标店自己的资源 ID | 不复制源店 GID，不创建商品/页面/媒体 |

metafield owner 首期支持 shop、product、product variant、collection、page。product、
collection、page 可使用明确 handle；variant 首期使用逐店显式 GID 映射，避免把不唯一
的 SKU 当主键。shop 通过当前目标店查询解析。metaobject 用 type + handle，支持逐店
定位覆盖；同一逻辑记录在不同店的定位差异写在输入中。

第一版非引用值范围：single_line_text_field、multi_line_text_field、url、boolean、
number_integer、number_decimal、date、date_time、color、json，以及固定 API schema
确认支持的对应 list 类型。引用范围：product_reference、variant_reference、
collection_reference、page_reference、metaobject_reference 及对应受支持的 list。
发布时给出逐项测试过的能力表；未知类型明确 UNSUPPORTED，不当字符串蒙混写入。
rich_text_field、file_reference、mixed_reference、测量/货币等其它类型留待独立扩展。

先检查 definitions，再写值，再读取值。已有无 definition 的 metafield 允许按它现有的
明确 type 更新；缺少 type 则阻断。创建 metafield 需要兼容的既有 definition。创建
metaobject 必须已有 definition，且提供全部 required fields；缺定义输出需要准备的
schema 差异，不自行建定义。商家定义由商家管理；app-owned 定义的 TOML 生命周期不
并入本工具。第一版拒绝 app-owned / reserved namespace/type。

## 3. 输入与配置

只保留两种职责不同的输入，不新增全局配置、自动发现链或通用插件系统：

- `--stores-config`：调用者已有的非敏感店铺清单、每店 API 版本与鉴权环境变量名称。
- `--input`：本次操作的字段、值、来源、资源映射和业务 recipe 配置。

所有路径由参数显式提供，相对路径以调用 cwd 为基准；清单内相对文件路径以清单目录
为基准。不得回溯搜寻凭据文件。只从进程环境取 token；配置存环境变量名，不存其值。
首期支持每店 access token；不自动复用主题 CLI 登录态，不实现登录/OAuth token 服务。

合成店铺配置示意：

```json
{
  "schemaVersion": 1,
  "stores": [
    {
      "id": "store-a",
      "shopifyStore": "example-a",
      "enabled": true,
      "apiVersion": "2026-10",
      "auth": { "accessTokenEnv": "SHOPIFY_ADMIN_TOKEN_STORE_A" }
    },
    {
      "id": "store-b",
      "shopifyStore": "example-b",
      "enabled": true,
      "apiVersion": "2026-10",
      "auth": { "accessTokenEnv": "SHOPIFY_ADMIN_TOKEN_STORE_B" }
    }
  ]
}
```

第一版统一固定已验证的 Admin API `2026-10`；其它版本先报 UNSUPPORTED，不使用
`latest/unstable` 或静默降级。请求返回的实际 API 版本必须与计划一致。
执行身份冻结为 canonical shop ID/domain + app installation/app identity；更换 token
但应用身份未变可通过，跨身份则重新计划。API 权限仅表示可调用，不代替用户授权。

最小混合清单：

```json
{
  "schemaVersion": 1,
  "metafields": [
    {
      "id": "download-url",
      "owner": { "kind": "shop" },
      "namespace": "custom",
      "key": "download_url",
      "type": "url",
      "value": "https://cdn.example.com/app-4.2.0.exe"
    }
  ],
  "metaobjects": [
    {
      "id": "shipping-faq",
      "type": "faq",
      "handle": "shipping",
      "fields": {
        "question": { "type": "single_line_text_field", "value": "多久发货？" },
        "answer": { "type": "multi_line_text_field", "value": "通常在两个工作日内发货。" }
      }
    }
  ]
}
```

清单不包含隐式全店选择。`--stores` 必填，可列出 ID 或显式 `all`；`all` 不能用作店铺 ID，仅展开当时
enabled 店铺并冻结，后续 apply 不重新展开。disabled 店铺不得被默认带入。重复 alias
解析为同一 canonical shop，或两个记录写同一目标字段时，均拒绝。

值以自然 JSON 表示，Go decoder 保留 JSON number 的十进制精度，再由 type codec
转成 Shopify wire value。对象 key 排序、list 顺序保留；不将数字转 float64，不进行
跨类型隐式转换。未提供字段表示不操作，`null` 不是删除，空字符串/空列表仅在对应
type 与 definition 允许时作为显式值。清单键名严格匹配大小写，未知字段、重复 JSON key、重复记录 ID 报错。

## 4. 三种输入模式使用同一计划

### 显式值

上述 `value` 直接给出期望值；每个清单记录只声明本次选定字段。类型不匹配时不能
通过修改 definition 或已有 type 自动修复。

### 源店复制

metafield 记录以 `from` 替代 `value`，包含 source store、owner、namespace、key；
metaobject 记录以对象级 `from`（store/type/handle）加明确 `fieldKeys` 选择源字段，
与显式 `fields` 互斥。source 与所有 targets 必须可访问；不接受自由查询或全表导出。
默认保持 source/target type、namespace/key 或 metaobject type/field key 一致；差异
必须在清单逐项映射。源与目标解析为同一实际字段时拒绝。

plan 只保存选中源字段的并集、来源身份和读取时间，计入计划 hash。apply 使用已审阅快照，不重新
读取最新源值并偷偷改变计划。源更新后要同步新值，需要新 plan。

### 软件版本 recipe

`--recipe software-version` 读取清单中的 recipe 配置及 `--channel / --platform /
--version`。recipe 配置包含逻辑平台到任意 owner/namespace/key 的映射、版本校验和
下载 URL 文件名中的版本提取规则。渠道与版本格式由清单指定。
只替换 path 最后一段中明确命名的 version 捕获组；保留目录、query、fragment。
不提供任意脚本、shell 或模板执行。平台参数必须显式给出单项、列表或 `all`。
不存在、未知或无法替换的选定字段报错；不通过模糊的“字符串包含目标版本”判成功。
输出进入同一 DesiredChange 模型，不能绕过 plan-bound apply。公开例子仅使用合成产品和店铺。

## 5. 命令合同

以下示例里的 `custom-data-sync` 表示安装 Skill 的 wrapper 或对应 Go binary；不要求
安装时修改 PATH。每条命令均支持 `--format text|json`，JSON 输出有 schemaVersion。

| 命令 | 行为 |
| --- | --- |
| `doctor --stores-config ... --stores ...` | 本地配置、依赖与环境变量存在性检查；不输出值、不联网 |
| `plan --input ... --stores ... --stores-config ...` | 只读取源与目标，输出稳定 diff、阻断项和 plan |
| `apply --plan ...` | 再次只读预检并记录 preview binding；零业务写入 |
| `apply --plan ... --execute --expect-plan <sha>` | 按与 preview 相同的身份和计划执行，逐批自动回读 |
| `readback --plan ...` | 单独联网比对目标与已冻结期望值；不补写 |
| `inspect --plan ...` | 离线检查 plan/receipt 完整性与下一步；不读凭据、不联网 |
| `plan --reconcile <plan> --out <new-run-dir>` | 保留原 desired 和 scope，读取现状后生成恢复计划 |
| `plan --restore-from <run> --out <new-run-dir>` | 将符合条件的旧值生成新的反向计划；不直接回滚 |

正常流程：

```bash
custom-data-sync plan --input desired.json --stores store-a,store-b \
  --stores-config stores.config.json --parallel 2 \
  --out .runtime/custom-data-sync/run-a --format json
custom-data-sync apply --plan .runtime/custom-data-sync/run-a/plan.json
custom-data-sync apply --plan .runtime/custom-data-sync/run-a/plan.json \
  --execute --expect-plan '<preview 输出的 sha256>'
custom-data-sync readback --plan .runtime/custom-data-sync/run-a/plan.json
```

`plan` 参数还包括 `--on-missing error|create`（默认 error）、`--require-cas`
（默认 false）、`--out <new-run-dir>`、`--parallel`（默认 1）。
`--out` 必填且必须是新的 run 目录；请求固定 30 秒 timeout，支持进程取消信号。
计划和回读只访问选定范围；不读客户/订单或整店数据库。

apply/readback 只接受 plan 指向的身份与数据范围；apply 不接受额外 input、stores、
recipe、platform 或期望值来改变计划。运行与恢复直接使用 plan 中冻结的店铺连接配置和 token 环境变量名，不支持
运行时重新指定 stores-config；canonical shop、app identity、scopes、API version 必须完全一致。
`--expect-plan` 防止执行与 preview 不同的内容；hash、plan 文件和 preview 都不是
授权本身。Skill 基于用户已批准的具体范围执行，不因分命令重复索取同一授权。

离线 fixture 通过 `plan --snapshot` 替代网络读取；artifact 标记 `executable=false`，
不能被真实 adapter 执行。真实连接验证发生在 plan/preview，不让 doctor 偷偷联网。
`input`、`reconcile`、`restore-from` 三种 plan 意图来源互斥；snapshot 只可配合 input，
不得为恢复计划替换真实远端现状。recipe 仅在 input 模式下编译，不能再次改写恢复意图。

## 6. Shopify 写入与并发合同

### Metafields

用 `metafieldsSet`；更新必须带读取的 `compareDigest`，创建必须显式发送 null 而不是
省略该属性。第一版每个 mutation 固定一项，低于 25 项上限且 payload 不超过 10 MB；
按资源依赖、店铺和稳定顺序执行，使 intent/accepted/readback 按项归因。
原子性仅属于单次 mutation，不扩展到多个批次或店铺。
依据：[metafieldsSet](https://shopify.dev/docs/api/admin-graphql/2026-10/mutations/metafieldsSet)。

### Metaobjects

使用 `metaobjectUpsert` 的 `metaobject.fields` 做字段级 patch。禁止用会清空未提供
字段的 `values` 全量替换模式；未选字段保持目标侧原值。新记录需 `on-missing=create`；
已有记录不写 capabilities、status、handle 或 template suffix。新记录的 definition
若启用 publishable，显式设 DRAFT；否则不发送 publishable 配置。更新既有 ACTIVE
记录可能立即影响前台，计划必须指出这一影响，不能用“不 publish theme”宣称无影响。
依据：[metaobjectUpsert](https://shopify.dev/docs/api/admin-graphql/2026-10/mutations/metaobjectUpsert)、
[capabilities](https://shopify.dev/docs/api/admin-graphql/2026-10/input-objects/MetaobjectCapabilityDataInput)。

2026-10 稳定版 Metaobject 及 Upsert 合同没有 compareDigest；不能借用 unstable 接口
或把 updatedAt 当服务器端 CAS。元对象 plan 标记 `concurrencyGuard=read-check-readback`，
元字段标记 `concurrencyGuard=compareDigest`，预览分别呈现。元对象每次写前重新读取
对象身份、完整 fields、definition 和 status，发现漂移立即停止；写后检查期望 patch
及非目标字段。但读写间仍可能发生同字段覆盖，工具无法保证发现或避免该窗口。
用户要求强 CAS 时传 `--require-cas`，包含元对象写操作的计划即阻断，不静默降级。
依据：[Metaobject](https://shopify.dev/docs/api/admin-graphql/2026-10/objects/Metaobject)、
[Upsert input](https://shopify.dev/docs/api/admin-graphql/2026-10/input-objects/MetaobjectUpsertInput)。

## 7. 引用与依赖

引用使用逻辑 locator，不接受跨店原样复制 GID。每个 target 单独 resolve；显式 GID
必须声明所属 store 并验证资源类型/存在性。product/collection/page 通过唯一精确 handle
解析；variant 用逐店 GID；metaobject 用 type + handle。零命中、多命中、reference
definition 限定不兼容均在任何写入前阻断。

同一清单可先声明 metaobject，再用 `{"ref":"shipping-faq"}` 或有序 ref 列表引用它。
plan 用稳定 operation ID 和符号引用建立 DAG；缺失引用、重复目标和循环依赖拒绝。
计划创建的对象须完成写入与回读，才能将返回的目标 GID 绑定给依赖操作。运行时只允许
填入已声明操作产生且验证通过的 GID，不能借此新增目标或字段。每店内部按 DAG 串行。

## 8. 多店执行与结果

执行前完成所有目标的身份、权限可用性、资源、definition、字段值、digest、类型、引用
和计划完整性检查；一个失败则本次没有任何 mutation。随后每批写入前再次核对其目标
前置状态。读请求可按节流信息有限重试；写请求传出后出现超时/断连，不自动重放。

`--parallel` 仅控制跨店 worker；默认 1。失败后停止领取新店和开始新批次；已发出的
请求可能完成，必须等它们形成可确认结果或明确 UNKNOWN，不能声称并发立即撤销。
每个接受的 mutation 后立即回读，验证 canonical value、引用指向和身份。部分成功
保留逐操作结果，不自动反向写入。请求被接受不等于回读已验证。

单操作状态区分 PLANNED、NOOP、BLOCKED、WRITE_INTENT、WRITE_ACCEPTED、VERIFIED、
FAILED、UNKNOWN、SKIPPED_AFTER_FAILURE。readback 的匹配结果叫 OBSERVED_MATCH，
不能在缺少写入确认时追认“本工具已写成功”。有阻断项或缺少核验目标时返回 BLOCKED。
写入接受后记录 mutation 返回的 ID，即时回读、独立回读和恢复都须检查已知资源 ID。

汇总区分 PLANNED、PREVIEWED、NOOP、SUCCEEDED、BLOCKED、FAILED、PARTIAL、
NEEDS_ATTENTION、CANCELLED；PARTIAL 与 UNKNOWN 可同时存在于细项，汇总必须保留
`hasUnknown`。命令结果包含 action counts、selected/skipped scope、plan SHA、
canonical identity、API version、concurrency guarantees、receipt path、next action。
exit 0 仅表示当前命令成功，需同时读取 command/status；2 为参数或 setup 错误，
3 为冲突/前置条件阻断，4 为 partial/unknown，1 为其它失败，130 为取消。

## 9. Plan、receipt 与恢复

最小 run 目录为 `plan.json`、`receipt.json` 和追加式 `attempts.jsonl`。plan 包含批准
范围、before/desired、定义摘要、类型、前置条件、依赖、分批、策略和规范化 hash；
receipt 只追加执行观察与状态，不修改 desired。它们包含业务值，只留消费侧 owner-only
目录，拒绝 symlink/path escape 与覆盖已有 run；不记录凭据或原始敏感 HTTP 报文。

写前持久化 intent，写后持久化 response/readback；记录落盘失败必须停止新写入并报告
已知或未知远端状态。run 级互斥锁阻止两个 apply 并发；残留锁不得自动按时间删除。
已有 mutation intent 的 run 不可再次 execute，以免 uncertain outcome 被盲重放。
plan hash 用于完整性和批准内容绑定，不宣称防御能重写全部本地文件的攻击者。

恢复路径是 inspect → readback → plan --reconcile → 新 preview/execute。readback 不
改变历史写入归因；reconcile 保留旧 plan 的 scope、desired、source snapshot 和 provenance，
重新读取目标：当前等于 desired 的项为 NOOP；未验证成功且当前仍等于原 before 的项
可重建待执行操作；其它情况报冲突。已 VERIFIED 后又被改动的项不得自动重新覆盖。
原本缺失的目标创建后若已完整匹配 desired，可作为 OBSERVED_MATCH 重新绑定引用，
不能追认原工具写入成功。此路径帮助续做，不承诺自动恢复跨店一致性。普通 source-copy
重新 plan 会读取新源，属于新意图，需要按新 diff 批准。

`--restore-from` 仅对有已验证 after 和完整 before 的既有值生成反向候选。当前值与
本 run 的 after 不一致则阻断，不能覆盖后续人工编辑；反向写也使用新的 CAS/元对象
检查、授权和回读。原先不存在的记录需要删除才能完全回退，第一版不支持；凡选定 run
包含此类创建、选定字段原先不存在、缺失 before 或 UNKNOWN，输出阻断清单，不把部分
恢复称为完整回滚。反向计划中的元对象仍保留 checked 的并发保证，不升级为 CAS。

## 10. 安装面、实现和分发

```text
skills/shopify-custom-data-sync/
  SKILL.md
  agents/openai.yaml
  references/{input,execution,shopify-api}.md
  assets/examples/                  # 合成店铺/混合数据/版本 recipe
  scripts/custom-data-sync.sh
  scripts/custom-data-sync-go/
    go.mod
    cmd/custom-data-sync/main.go
    internal/syncer/                  # codec、config、planner、adapter、runner、recovery、runstore、CLI
```

Go module 对齐仓库 Go 1.25.1，沿用已有产品的标准库 `flag` 与显式依赖注入；这棵固定
命令树不需要 Viper 的自动环境覆盖，也不新增框架依赖。写入范围只能来自显式参数和
已冻结 plan，不能被环境变量覆盖。adapter 与 HTTP transport 显式注入，artifact store 用隔离临时目录进行落盘故障测试。
相关领域逻辑保留在单一 internal/syncer 包，避免仅为目录层级引入互相转换的模型。

wrapper 按显式 trusted binary → bundled Go source → NEEDS_SETUP 选择；临时 build
使用本地 toolchain、关闭 workspace/继承 build flags，保留调用 cwd 并原样透传 exit。
不在安装目录写业务文件，不依赖 provider 其他 Skill 的 scripts，不自动下载 latest。
HTTP 仅访问校验后的 Shopify canonical host，禁止携带凭据跨 origin redirect。

Skill 入口保持简短：能力与边界、识别输入、plan/apply/readback、失败处理；字段 schema、
recipe、状态解释按需链接 references。无需用户理解 Go 包结构。安装建议形式为
`npx skills add JulCyan/agent-skills --skill shopify-custom-data-sync --copy`，但只有公开
引用真正包含该 Skill 后才能宣称这条安装命令可用。binary Release 为独立后续交付。

## 11. 验收与实施顺序

先实现统一输入与 fake adapter，再分别实现两类资源 adapter，最后完成混合依赖、
故障恢复和安装验收；这个顺序不缩减第一版同时支持两类数据的范围。

必须演练的场景：两个非软件业务的 metafields、多店 FAQ metaobjects、创建对象后绑定
产品引用、Windows-only recipe、店铺映射错误、definition 不兼容、跨店 GID、循环引用、
CAS 冲突、元对象写前漂移/竞态窗口、非目标字段保留、请求超时、partial、回读不一致、
receipt 写入失败、冷启动复验与再次执行阻断。

所有自动化只用合成 fixture/fake HTTP。生成的 GraphQL 必须对固定 API 版本验证。
真实验收另限定 source/target 店铺、app 身份、owner/namespace/key/type/handle；先单店
再多店，并把 Admin readback、前台展示、开源安装和 Release 证据分别记录。
本设计不提出性能指标；不得把并发参数或一次运行耗时表述为性能提升验收。

## 实施细化

- JSON 数字不经 float64；整数按 Shopify ±9007199254740991 范围验证，decimal 最多
  13 位整数/9 位小数；数字列表 wire 使用字符串数组，日期时间保留小数秒。
- source 读取按店铺与资源复用同一快照，保存 source identity；恢复不重读来源。
- accepted 后 mismatch 仍保留 writeAccepted 标记，结果为 PARTIAL；证据不确定优先
  NEEDS_ATTENTION。restore 同时检查运行级 HasUnknown 和逐项 verified evidence。
- 对路径拒绝 symlink；macOS 临时目录测试使用物理路径。单次自动化测试不声称吞吐性能。

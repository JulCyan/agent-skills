## Purpose

向 Agent 提供自包含的 Shopify Custom Data 单向同步能力，第一版同时处理 metafield
values 与 metaobject entries，并保留明确的计划、执行、回读和恢复边界。

## ADDED Requirements

### Requirement: 第一版必须同时覆盖两类自定义数据

系统 SHALL 同时支持商家自有的 metafield values 与 metaobject entries，不得仅提供
软件版本 recipe。definitions SHALL 仅作只读兼容检查，公开描述不得声明尚未实现的操作。

#### Scenario: 混合非软件业务输入

- **WHEN** 清单包含产品保养说明 metafield 与 FAQ metaobject 的字段更新
- **THEN** 系统用同一 plan/apply/readback 流程处理两者，且核心模型无需版本号或平台

#### Scenario: Definition 缺失或不兼容

- **WHEN** 创建字段缺少 definition，或 metaobject type/required fields/type 校验失败
- **THEN** plan 列出阻断原因，任何写入前整体停止，不自动创建或修改 definition

#### Scenario: 已有无定义元字段

- **WHEN** 选定 metafield 已存在但没有 definition，且远端 type 明确并受支持
- **THEN** 系统可按该 type 计划更新，不要求为旧值隐式创建 definition

### Requirement: 输入和作用范围必须明确

系统 SHALL 接受严格 JSON 的值清单、明确源字段复制和受控 recipe；SHALL 要求显式
目标店铺，拒绝未知字段、重复键、重复写入目标、隐式全店选择及任意执行代码。

#### Scenario: 显式 all 的冻结

- **WHEN** 用户在 plan 显式选择 all，之后配置新增 enabled 店铺
- **THEN** apply 仍只处理 plan 已列出的店铺，不扩展到新增店铺

#### Scenario: 选择和输入没有歧义

- **WHEN** 店铺 ID 是保留字 all，或清单键名大小写与 schema 不符
- **THEN** 拒绝输入，业务 JSON 值内的键仍保留原始大小写

#### Scenario: 数据类型与空值

- **WHEN** 输入含未知类型、类型不匹配、null 删除意图或损失精度的数字
- **THEN** 系统在写入前拒绝；遗漏字段不得被解释为清空

#### Scenario: 默认缺失行为

- **WHEN** 目标记录不存在且未选择 on-missing=create
- **THEN** 计划阻断，不把该项静默 skip 并宣称完整成功

### Requirement: 源复制必须保持已审阅快照

系统 SHALL 在 plan 冻结选定源字段、读取时间与 hash；apply SHALL 执行该快照。

#### Scenario: 仅保存选中源字段

- **WHEN** 多个记录从同一源元对象复制不同字段
- **THEN** 计划仅持久化所选源字段的并集，目标写前快照仍可校验非目标字段

#### Scenario: 源在预览后改变

- **WHEN** source value 在 plan 之后变化
- **THEN** apply 不悄悄使用新值；同步新值必须生成新 plan

### Requirement: 资源与引用必须按目标店解析

系统 SHALL 将逻辑 locator 解析为每个目标店自己的 ID，验证类型、存在性和 reference
约束；SHALL 对同清单中的新 metaobject 依赖建立无环图。

#### Scenario: 跨店引用

- **WHEN** 源字段引用源店的产品或元对象
- **THEN** 系统解析对应目标资源，不原样写入源店 GID；不能唯一解析时整体阻断

#### Scenario: 先创建后引用

- **WHEN** 显式 create 的 metaobject 被同清单产品 metafield 引用
- **THEN** 对象创建和回读成功后才绑定目标 GID 并执行依赖字段，且不扩大已计划范围

#### Scenario: 循环或重复

- **WHEN** 依赖形成环、存在缺失 ref，或不同记录解析为同一实际写入目标
- **THEN** 系统在任何 mutation 前报错

### Requirement: 软件 recipe 必须可配置且复用通用执行链

系统 SHALL 从配置读取 owner/namespace/key、channel/platform 与版本提取规则；
SHALL 仅替换 URL 文件名中的版本捕获组，不包含专用 mutation 旁路。

#### Scenario: Windows-only

- **WHEN** recipe 显式选择 windows 和一个 channel
- **THEN** 计划只包含这些映射字段，Mac、其它 channel、URL 目录/query/fragment 不被改变

#### Scenario: 非预设版本体系

- **WHEN** 商家使用不同字段名及 4.x stable / 5.x preview 等规则
- **THEN** 配置可表达规则，无需修改 Go 源码；不支持的匹配情况明确报错

### Requirement: 真实写入必须绑定已预览计划

系统 SHALL 使 plan 与普通 apply 均零业务写入；仅 apply --execute 且 expect-plan 匹配
最新 preview 的内容、身份、API version 与前置条件时进入写入。预览与 hash SHALL NOT
被视为用户授权证明。

#### Scenario: 参数改变计划

- **WHEN** apply 试图额外指定 stores/input/platform，或计划内容、shop/app identity 已变
- **THEN** 系统拒绝执行，要求针对新内容重新计划和预览

#### Scenario: 离线 fixture

- **WHEN** 计划来自 snapshot fixture 而非真实只读 adapter
- **THEN** artifact 标为不可执行，真实 adapter 在发出请求前拒绝执行它

### Requirement: 元字段必须使用服务器端 compare-and-swap

系统 SHALL 对 metafield 更新发送 compareDigest，对显式创建发送 compareDigest=null；
SHALL 遵守每批 25 项与 10 MB 请求限制，不宣称多批次或跨店事务。

#### Scenario: 更新期间发生冲突

- **WHEN** Shopify 拒绝 stale compareDigest
- **THEN** 该批不成功，系统停止新批次并保存错误，不无条件重试覆盖

### Requirement: 元对象必须使用部分字段更新并准确声明并发保证

系统 SHALL 使用 metaobjectUpsert 的 metaobject.fields，仅更新选定字段；SHALL NOT
使用 values 全量替换。2026-10 的元对象写入 SHALL 标记为 read-check-readback，不能
宣称 CAS、无丢失更新或所有并发冲突均可检测。

#### Scenario: 保留非目标字段

- **WHEN** 对象已有 question、answer、internal_note，仅选择 answer
- **THEN** 写入 payload 只含 answer，回读检查其它字段未被本操作清空

#### Scenario: 写前漂移

- **WHEN** 写前即时读取发现对象 fields/status/identity/definition 与计划不一致
- **THEN** 阻断该操作和后续依赖，已完成项如实记为 partial

#### Scenario: 强一致要求

- **WHEN** 用户选择 require-cas 且计划存在元对象写入
- **THEN** 系统报告稳定版不支持相同保证并阻断，不换用 unstable 或默默降级

#### Scenario: 新建与可见性

- **WHEN** 显式创建启用 publishable 的 metaobject
- **THEN** 计划明确新建为 DRAFT；已有对象不写 status，且预览说明更新 ACTIVE 内容的影响

### Requirement: 多目标必须先全量预检再写入并立即回读

系统 SHALL 在任何 mutation 前完成所有目标的预检；每批接受写入后 SHALL 立即回读，
逐店依赖串行，parallel 仅控制跨店 worker。

#### Scenario: 其中一店预检失败

- **WHEN** 任一目标的身份、读取、权限、definition 或引用检查失败
- **THEN** mutation call count 为零，不能先写成功读取的店铺

#### Scenario: 并发执行中失败

- **WHEN** 一店失败时其它 worker 已有请求在途
- **THEN** 不启动新店或新批次，收集在途结果，分别报告已验证、失败、跳过与未知

#### Scenario: 回读目标不完整或被替换

- **WHEN** 计划有阻断项、没有操作，或回读 ID 与已知 ID 不同
- **THEN** 不得报告整体匹配，ID 不符时停止依赖写入且不得在恢复时绑定替代对象

#### Scenario: 回读不一致

- **WHEN** API 接受写入但回读值或非目标字段不符合合同
- **THEN** 命令返回非零并记录 mismatch，不能仅凭 mutation response 报成功

### Requirement: 结果未知时不得盲重放

系统 SHALL 写前持久化 intent，区分 accepted、verified 与 unknown；SHALL 防止同一
run 并发或有 mutation intent 后再次 execute。写请求结果未知 SHALL 进入只读恢复。

#### Scenario: 请求超时或记录失败

- **WHEN** 写请求可能送达后断连，或远端写入后的 receipt 无法落盘
- **THEN** 停止新写入并报告已知/未知状态，不自动重试 mutation 或自动回滚

#### Scenario: 冷启动复验

- **WHEN** 新进程执行 inspect 和 readback
- **THEN** inspect 只读本地；readback 只读远端，将匹配标为 OBSERVED_MATCH，不能据此伪造写入归因

### Requirement: 恢复和反向计划必须保留后续编辑

系统 SHALL 以新的 reconcile plan 完成恢复，保留原 scope、desired 与 source snapshot，
只重建当前仍为原 before 且尚未 verified 的操作，当前已为 desired 的项记为 NOOP；
restore-from SHALL 只使用完整且已验证的 before/after，
并检查当前值仍匹配原 after，不自动删除新建资源或静默执行不完整回滚。

#### Scenario: 续做时源更新或目标被编辑

- **WHEN** 原 source 已变化，或已经 VERIFIED 的目标后来偏离 desired
- **THEN** reconcile 不采纳新 source，且对后者报冲突，不自动再次覆盖

#### Scenario: 后续人工修改

- **WHEN** 当前值已不同于原 run 的 verified after
- **THEN** 反向计划阻断，不覆盖人工后续编辑

#### Scenario: 原 run 包含创建或未知结果

- **WHEN** 回退需要删除新资源、缺少 before 或原结果 UNKNOWN
- **THEN** 返回明确阻断清单，不宣称已生成可完整回滚的计划

### Requirement: Skill 必须可独立安装且证据分层

系统 SHALL 将安装单元完全放在 skills/shopify-custom-data-sync 中，从自身目录解析
依赖，在外部 cwd 运行；SHALL 仅使用合成公开样例，真实业务值和凭据不得进入 provider。

#### Scenario: 独立复制安装

- **WHEN** 从 tracked snapshot copy-install 后移除 provider 路径可见性
- **THEN** help、doctor 与离线混合 plan/inspect 仍可运行，输出留在调用侧

#### Scenario: 环境不完整

- **WHEN** 缺少可信 binary 或本地 Go，或计划店铺缺所需环境变量
- **THEN** 返回结构化 NEEDS_SETUP，不下载 latest、不读取凭据文件或打印 token

#### Scenario: 本地验收通过

- **WHEN** fake tests、安装验收和公开扫描通过
- **THEN** 报告只声明对应本地证据，不升级为 Shopify readback、前台、Release 或 Live 成功

# 通用 Shopify Custom Data Sync

## Why

商家在多家店维护商品属性、FAQ 或下载链接时，需要先查看每个字段的差异，
再按确认范围同步并复验。用同一套 `plan / apply / readback` 命令处理这些场景，
让字段名称、平台和版本规则都由商家配置。

## What Changes

- 新增 `shopify-custom-data-sync`，由精简 Skill 指令与确定性 Go CLI 共同组成。
- 第一版同时交付 metafield values 与 metaobject entries 的计划、更新、显式创建和回读。
- 提供显式值到多店、源店到目标店、业务 recipe 三种输入方式，统一编译为同一种 plan。
- 软件版本更新作为 `software-version` recipe 保留；channel、platform、字段和版本规则
  来自调用者的输入，不再决定核心模型。
- `apply --plan` 默认只读预检；`apply --plan --execute` 才写入，写后自动回读；
  独立 `readback` 用于复验，`inspect` 用于离线检查运行状态。
- 按目标店解析 owner 与引用，支持先创建 metaobject 再绑定引用的无环依赖。
- 明确两类数据的并发保证不同、跨店非事务、失败恢复与反向计划的限制。
- 发布前覆盖发现安装、跨 cwd、copy-install、合成 executor tests 与公开内容扫描。

## Scope

第一版交付可安装 Skill、Go 执行器和合成验收，覆盖以下能力。

| 能力 | 第一版范围 |
| --- | --- |
| Metafields | shop、product、product variant、collection、page 的明确字段 |
| Metaobjects | 已有 merchant-owned definition 下的 entry 字段更新与显式创建 |
| Definitions | 只读发现、类型/约束兼容检查；不自动创建、迁移或修改 |
| 输入 | 严格 JSON 同步清单、源店字段复制、参数化软件版本 recipe |
| 引用 | product / variant / collection / page / metaobject 及受支持的列表引用 |
| 恢复 | 独立回读、重新计划、已存在值的受控反向计划 |

## Non-goals

- 通用 ETL 平台、定时服务、双向实时同步、任意脚本/GraphQL 执行器。
- 订单、客户、价格、库存、媒体文件、主题代码、模板 JSON 或翻译数据同步。
- 自动删除、清空未选字段、重命名资源、定义迁移、自动回滚或自动发布 metaobject。
- 第三方 app-owned、Shopify reserved 数据及凭据管理。
- 自动部署到消费项目或在安装测试期间访问真实店铺。

## Capabilities

### New Capabilities

- `shopify-custom-data-sync`：统一输入、资源定位、类型与引用、计划执行回读、
  分类型并发合同、恢复、独立安装及证据边界。

### Modified Capabilities

无；不改变已有三个产品 Skill 的行为。

## Impact

实施时新增 `skills/shopify-custom-data-sync/`，扩展仓库安装发现、Go、shell 和
公开内容验收入口。消费侧沿用显式店铺配置，增加一份表达数据意图的同步清单；
真实配置、plan、receipt 与业务快照留在消费侧，不进入公开仓库。

## Cannot Claim

规格通过不代表执行器已实现；本地 fake 测试不代表 Shopify readback 已验收；
copy-install 不代表已发布 GitHub/Release；Admin 回读一致不代表前台展示已验收。
Metaobject 的即时读与写后回读不构成原子 compare-and-swap，多个 mutation 或店铺
之间没有共同事务。数据写入可能被已有前台立即使用，不由 development theme 隔离。

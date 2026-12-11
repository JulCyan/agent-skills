---
name: shopify-custom-data-sync
description: 计划、预览、执行并回读 Shopify metafields 与 metaobjects 的显式值或跨店同步；支持参数化软件下载版本 recipe、引用依赖和受控恢复。适用于 merchant-owned Custom Data，不管理 definition、订单、主题或媒体。
---

# Shopify Custom Data Sync

把明确的数据意图编译成可审阅的 plan，通过同一执行器完成 preview、execute、readback。
软件版本更新是 recipe；普通产品字段、FAQ 元对象和引用使用通用模型。

## 入口与输入

从本 Skill 所在目录定位 `scripts/custom-data-sync.sh`，不要假设宿主仓库结构。
路径参数相对于调用者 cwd。先用 `--help` 查看命令；编写输入时读
[输入与类型](references/input.md)，准备恢复时读 [执行与恢复](references/execution.md)。

运行需要 POSIX shell 和 Go 1.25.1+，或显式可信 `CUSTOM_DATA_SYNC_BINARY`。
wrapper 不下载二进制，不读取 `.env`、CLI 会话或凭据文件；仅从配置指定的环境变量取 token。
`doctor --stores-config FILE --stores ID` 只检查环境变量是否存在，不验证远端身份。
固定使用 Admin GraphQL `2026-10`；版本和并发差异见 [Shopify 合同](references/shopify-api.md)。

示例以合成数据演示。令 `SKILL_DIR` 指向此 Skill 的真实安装位置：

```sh
"$SKILL_DIR/scripts/custom-data-sync.sh" plan \
  --stores-config "$SKILL_DIR/assets/examples/stores.json" \
  --input "$SKILL_DIR/assets/examples/desired.json" \
  --snapshot "$SKILL_DIR/assets/examples/snapshot.json" \
  --stores store-a --out ./custom-data-demo
"$SKILL_DIR/scripts/custom-data-sync.sh" inspect --plan ./custom-data-demo/plan.json
```

snapshot plan 永远不可执行。真实计划去掉 `--snapshot`，需要授权范围内的远端读取。

## 操作流程

1. 明确目标 store IDs、资源与字段、数据来源，以及缺失时阻断或显式创建。
   只同步已指定内容；没有默认全店选择。`--stores all` 冻结当时 enabled 店铺列表。
2. `plan --stores-config FILE --input FILE --stores ID[,ID] --out NEW_DIR`。
   展示 canonical shop/app 身份、before/desired、创建/更新/no-op、引用依赖、blockers
   和 `concurrencyGuard`。源店值在此时冻结。
3. `apply --plan RUN/plan.json` 做只读全目标预检；这一步不是写入授权。
4. 写入前核对用户授权是否覆盖本次身份、店铺、资源和字段。已有相同范围授权持续有效，
   不重复确认。否则先把可审阅差异、数据去向和影响范围说明清楚，再取得授权。
5. `apply --plan RUN/plan.json --execute --expect-plan SHA256` 执行当前已预览的计划，
   每项 mutation 后立即回读；执行参数不能扩大范围。变更意图须生成新 plan。
6. 用 `readback --plan RUN/plan.json` 复验当前状态；用 `inspect` 离线核查历史 receipt。
   出现 PARTIAL、UNKNOWN、证据故障或遗留锁时停止执行，按恢复文档生成新计划。

## 不可省略的边界

- 默认零 mutation；definitions 只读检查，不自动创建、迁移、改权限、删除或发布。
- shop/product/variant/collection/page metafields 与 merchant-owned metaobjects 才在范围内。
  引用必须逐目标店定位，不能直接复制另一店的 GID；variant 使用显式逐店 GID。
- metafields 使用 `compareDigest`；2026-10 metaobjects 使用即时读、局部写和回读，
  **没有原子 CAS**。用户要求强 CAS 时传 `--require-cas`，元对象写入将被阻断。
- 跨店、跨 mutation 不是事务。失败停止新任务，收集已在途结果；不自动重试 mutation，
  不重放有 write intent 的运行，不自动回滚，不删除锁绕过保护。
- plan/receipt 含业务数据，保存在 owner-only 的本地运行目录，勿提交或公开；
  CLI 输出的业务差异也按同样边界处理。hash 检查损坏和已审核内容漂移，不是数字签名。
- Admin 一致、前台展示、GitHub 安装、Release、consumer rollout 和 Live 是独立证据。
  development theme 不隔离 Shopify 共享业务数据；数据修改可能立即影响已有前台。

任务结束报告实际身份与读写范围、状态、run 路径、已验证内容和仍缺的验收证据。

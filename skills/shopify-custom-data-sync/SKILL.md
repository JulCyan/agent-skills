---
name: shopify-custom-data-sync
description: 比较、更新或跨店同步 Shopify metafields 和 metaobjects，支持按平台更新软件下载链接。用于查看字段差异、按计划写入和回读验证，不管理定义、订单、主题或媒体。
---

# Shopify Custom Data Sync

先 `plan` 看每家店要改什么，确认范围后 `apply`，最后 `readback`。只要求比较或预览时停在只读步骤。
支持单店更新、多店复制和按平台更新软件下载链接。只处理已有定义下的元对象和受支持的元字段。

## 先试一次（离线，无需凭据）

从本 Skill 的实际安装目录定位脚本。以下示例使用项目内安装路径，其他位置请替换 `SKILL_DIR`。
需要 POSIX shell 和 Go 1.25.1+，也可以指定可信的 `CUSTOM_DATA_SYNC_BINARY`。输入和输出路径相对于当前工作目录。

```sh
SKILL_DIR="$PWD/.agents/skills/shopify-custom-data-sync"
SYNC="$SKILL_DIR/scripts/custom-data-sync.sh"
EXAMPLES="$SKILL_DIR/assets/examples"
"$SYNC" plan --stores-config "$EXAMPLES/stores.json" --stores store-a \
  --input "$EXAMPLES/desired.json" --snapshot "$EXAMPLES/snapshot.json" \
  --out ./custom-data-demo --format text
```

应看到两项更新，商品的 `custom.care` 和 FAQ 的 `answer`。需要复看时运行
`"$SYNC" inspect --plan ./custom-data-demo/plan.json --format text`。
快照计划不能执行。每次 `plan` 使用新目录。
离线 `plan` 和 `readback` 都要传 `--snapshot FILE`。路径变量为空时先修正变量，
不要为绕过参数错误而删掉这个选项。省略快照的普通计划会尝试连接店铺。

## 实际同步

1. 确认目标店、资源、字段和期望值或源店。按[输入示例](references/input.md)准备自己的
   `stores.json` 和 `desired.json`，替换示例店铺、资源及字段。核对[应用权限](references/shopify-api.md)。
   token 只从配置指定的进程环境变量读取，不放进清单或对话。首次使用建议先验证一家店。
2. 生成计划，逐店说明身份、字段、前后值、创建或更新、引用和阻断项。缺失默认阻断，
   只有明确要求创建时才加 `--on-missing create`。源店值在计划时冻结。

```sh
"$SYNC" plan --stores-config ./stores.json --input ./desired.json \
  --stores store-a --out ./run-1 --format text
"$SYNC" apply --plan ./run-1/plan.json --format text
```

3. 上面的 `apply` 只做预检。核对授权覆盖应用身份、店铺、字段、数据去向和影响。
   已有同范围授权可继续。否则先取得授权。用预检返回的 SHA256 执行，每次写入立即回读，再独立复验。

```sh
"$SYNC" apply --plan ./run-1/plan.json --execute --expect-plan '<预检返回的 SHA256>'
"$SYNC" readback --plan ./run-1/plan.json --format text
```

多店用 `--stores store-a,store-b`，`--stores all` 选择当时所有启用店铺。版本更新见
[software-version 参数](references/input.md#软件版本-recipe)。`--help` 查看全部选项，默认输出 JSON。
缺少环境变量时用 `"$SYNC" doctor --stores-config ./stores.json --stores store-a` 本地排查。
计划被阻断时修正输入后重新计划。写入中断或结果不确定时停止，按[执行与恢复](references/execution.md)核查。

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

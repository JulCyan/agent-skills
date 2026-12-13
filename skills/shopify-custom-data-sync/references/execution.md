# 执行证据与恢复

## 计划与执行

`--snapshot`、`--reconcile` 和 `--restore-from` 三者最多指定一项，且只能传一次。
显式传入空字符串、纯空白或重复路径会返回 `USAGE_ERROR`（退出码 2）。
恢复计划只接受一个恢复来源、`--out` 和可选的 `--format`。
这些参数错误会在读取输入前停止，不生成运行目录。请检查路径变量后按原模式重试。

`plan` 保存新的 `plan.json`、`receipt.json` 与 append-only `attempts.jsonl`。
运行目录 0700、文件 0600；拒绝符号链接和非普通 artifact；不能覆盖已有运行目录。
路径按调用者 cwd 解析，macOS 等系统的临时目录请使用物理路径，不能经 symlink 别名。

`apply --plan` 全量复验身份、scopes、before、definition 和外部引用，成功记录 PREVIEWED。
`apply --execute --expect-plan SHA` 要求同一 hash 的 preview，执行前再次全量复验。
所有目标通过后才开始 mutation。店内按依赖顺序，每个 operation 一个 mutation；每次
写之前即时读取比较、写之后立即回读。`--parallel` 只在 plan 时设置跨店并发，默认 1。
失败停止新任务；已经跨过 write intent 的在途请求仍会收集结果。

写前持久化 WRITE_INTENT，API 接受后 WRITE_ACCEPTED，回读符合后 VERIFIED。
`writeAccepted:true` 即使回读失败仍保留。HTTP、解析或版本异常不能证明未写入时记录
UNKNOWN；不自动重试任何 mutation。已出现 write intent 的运行不可再次 apply，遗留锁
也不通过删除来恢复。atomic rename、fsync 和 hash 检查用于可靠落盘/检测损坏，无法抵御
拥有同一 OS 身份且可任意改写证据的攻击者。

## 状态与退出码

| 状态 | 含义 | exit |
| --- | --- | --- |
| PLANNED / PREVIEWED | 计划或只读预检完成，未写 | 0 |
| SUCCEEDED / NOOP | 所需写入已回读，或没有写入 | 0 |
| OBSERVED_MATCH | 独立回读观察到匹配，不证明是谁写的 | 0 |
| USAGE_ERROR / NEEDS_SETUP | 参数、工具链或凭据环境未就绪 | 2 |
| BLOCKED | 冲突、范围/完整性/身份不符等，不能执行 | 3 |
| FAILED / MISMATCH | 失败或独立回读不一致 | 1 |
| PARTIAL / NEEDS_ATTENTION | 已接受部分写入或存在未知/证据故障 | 4 |
| CANCELLED | 取消；有未知结果优先返回 4 | 130 |

`--format json` 默认输出一个 envelope：schemaVersion、command、status、planSHA、路径、
计数、blockers、hasUnknown、nextAction，以及相关的 bindings/operations/observations。
`--format text` 展示逐店动作、所选字段的前后值、阻断原因以及回读结果。inspect 的 exit 0 只代表成功读到证据，不升级历史结果。
远端错误响应正文与 token 不输出；before/desired 是业务内容，不应公开。

计划有阻断项或没有可核验的目标时，`readback` 返回 BLOCKED。修正原因后重新生成普通计划。
写入返回的 ID 必须与回读 ID 一致。出现不一致会停止后续依赖写入，复验与恢复也会核对已知 ID。

## 三种后续动作

- `inspect --plan RUN/plan.json`：离线校验和显示原记录，不访问网络。
- `readback --plan RUN/plan.json`：独立读取当前状态，输出 OBSERVED_MATCH/MISMATCH，
  不覆盖原 receipt。离线计划须同时传 `--snapshot FILE`；真实计划不能拿 snapshot 冒充回读。
- `plan --reconcile RUN/plan.json --out NEW_DIR`：保留原源快照、desired、身份与目标范围。
  当前已匹配则新 plan 为 noop；未验证项仍等于原 before 可重新计划；其他漂移阻断。
  原 VERIFIED/NOOP 项的选定字段被后续修改时阻断，不覆盖人工改动。

reconcile 不提供 stores/input/version 等范围覆盖参数。失败源的修复不改变旧 desired；
确实需要采用新源值时，重新从输入生成普通 plan，再审核其新范围与差异。

## 反向计划

`plan --restore-from RUN_OR_PLAN --out NEW_DIR` 只生成反向计划。要求原条目 VERIFIED/NOOP、
完整 before/after、当前仍等于 verified after，且原 receipt 没有 unknown 标记。
引用需重新验证目标和 definition 约束。反向计划仍经过 preview、授权核对和 execute。

以下情况阻断：原创建项、原缺失字段（需要删除）、未知或未验证项、证据损坏、后续修改、
引用失效、定义不兼容。没有自动 rollback、事务恢复、删除或强行覆盖开关。

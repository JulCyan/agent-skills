# 任务

- [x] 补齐入口、字段与场景指南，逐项核对 parser、planner 和配置行为。
- [x] 添加空白 CSV、合成示例与素材、执行需求模板；不引入私有业务信息。
- [x] 先让安装测试消费尚未提供的公开示例并确认失败，再补齐样例验证成功。
- [x] 运行 Skill validation、copy-install／跨 cwd、相关 executor tests、公开扫描与 OpenSpec 校验。
- [x] 审阅 diff 并记录实际验证范围。

## 验证记录

- `node --test scripts/tests/sandbox-install.test.mjs`：RED 阶段因安装副本缺少示例素材而失败；补齐后通过。
- `npm test`：通过。公开扫描无 findings，40 项 Node 测试、三个 Go executor suite、shell 语法及四个 OpenSpec change 均通过。
- 公开扫描通过运行时环境追加本次已知私有标识；禁止标识值未写入仓库或日志。
- skill-creator 的 `quick_validate.py skills/shopify-media-sync`：通过。
- 三份入口／指南／交付模板的 17 个本地链接均可解析到 Skill 内部。
- `git diff --cached --check`：通过。

验证仅覆盖本地解析、安装、规划与 preview；未执行 Shopify 远端调用、页面验收或发布。

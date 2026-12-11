# 任务

- [x] 补齐入口、字段与场景指南，逐项核对 parser、planner 和配置行为。
- [x] 添加空白 CSV、合成示例与素材、执行需求模板；不引入私有业务信息。
- [x] 先让安装测试消费尚未提供的公开示例并确认失败，再补齐样例验证成功。
- [x] 运行 Skill validation、copy-install／跨 cwd、相关 executor tests、公开扫描与 OpenSpec 校验。
- [x] 审阅 diff 并记录实际验证范围。
- [x] 逐项核对 CSV 场景与填写指南，补齐七类场景、九份独立 CSV 及配套素材。
- [x] 验证全部场景的实际 plan／preview、三种主语言、纯 ALT 的缺失 evidence 拒绝及 ZIP 输入。
- [x] 复核空白表、交接模板、链接与公开措辞，重新运行验证。

## 验证记录

- `node --test scripts/tests/sandbox-install.test.mjs`：先后确认缺少素材、缺少独立场景 CSV 的 RED；补齐后 10 项测试通过，包含九种场景的 plan、preview、inspect 及四种纯文案场景的缺失 evidence 检查。
- `npm test`：通过。公开扫描无 findings，49 项 Node 测试、三个 Go executor suite、shell 语法及四个 OpenSpec change 均通过。
- 临时目录中的同名替换与仅图片 `plan --zip`／apply preview：通过，解包资源 SHA 与原素材一致；仅使用合成身份。
- 公开扫描通过运行时环境追加本次已知私有标识；禁止标识值未写入仓库或日志。
- skill-creator 的 `quick_validate.py skills/shopify-media-sync`：通过。
- 三份入口／指南／交付模板的 27 个本地链接均可解析到 Skill 内部；11 份 CSV 均符合八列结构。
- `git diff --cached --check`：通过。

验证仅覆盖本地解析、安装、规划与 preview；未执行 Shopify 远端调用、页面验收或发布。

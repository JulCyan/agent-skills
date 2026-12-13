---
name: locale-parity
description: 只读核对本地多语言 JSON 文案。适用于检查 i18n 翻译文件的缺键、多余键、空文案、未完成标记和双花括号变量丢失或重复。可检查整份文件或单个分组，不生成翻译，不连接远端词库。
---

# Locale Parity

先确认哪份文件定义应有的键、需要检查哪些目标语言，以及是否只查某个分组。
以用户指定的本地文件为准，避免自行选择基准语言或扩展到其他目录。
只传入已确认的文案文件。遇到 `RESTRICTED_PATH` 时停止检查该输入，
核对文件用途及父目录链接，不要通过改名绕过检查。

## 用两个样例试跑

只需 Node.js 22.20+。从本 Skill 的安装目录找到脚本和样例。
下面假设在项目根目录使用复制安装，其他位置请替换 `SKILL_DIR`。
检查器从调用目录解析输入路径。

```sh
SKILL_DIR="$PWD/.agents/skills/locale-parity"
CHECK="$SKILL_DIR/scripts/check.mjs"
node "$CHECK" --source "$SKILL_DIR/assets/en.json" --target "$SKILL_DIR/assets/es.json"
```

预期看到 `MATCH`、`keys=3`、`targets=1`、`issues=0`。
示例中的三个变量换了顺序，每个仍恰好出现一次。

## 检查项目文案

例如只核对两个文件的 `library` 分组，按输入顺序标为 `target[1]` 和 `target[2]`。

```sh
node "$CHECK" --source ./locales/en.json \
  --target ./locales/es.json --target ./locales/fr.json \
  --scope /library --json
```

- 全量检查时去掉 `--scope /library`。报告中的空路径 `""` 代表根对象。
- 从 [输入格式与诊断](references/checks.md) 确认变量语法、路径转义和限制。
  ICU、单花括号或其他插值语法需要对应的解析器。
- 按目标序号、键路径、原因汇总。只查一个分组时明确说出范围。
  若存在差异，列出受影响的键和缺失或多出的变量，保留原文和译文在本地。
- `MATCH`（0）仅表示所查范围结构和变量一致。相同文案可以合法，不推断翻译质量。
- `DIFFERENCES`（1）需要逐项核对。报告最多展示前 100 项，以 `issueCount` 为总数。
  核对者修正后可原样重跑。
- `BLOCKED`（2）表示检查未完成。根据 `reason` 排查输入后重跑，避免报告部分成功。
  检查器没有写入、上传、发布或恢复操作。

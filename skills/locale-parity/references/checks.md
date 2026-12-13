# 输入格式与诊断

## 输入

显式指定一个 `--source` 和至少一个 `--target`。每个输入是不同的本地普通
`.json` 文件，最大 4 MiB、最多嵌套 128 层。使用 UTF-8，可带 BOM 和一段
起始 `/* … */` 注释。根必须是对象，同一对象内不能有重复键。

检查器会在打开每个输入前核对指定路径和解析父目录链接后的路径。
常见凭据文件名（如 `credentials.json`、`cookies.json`、`access_token.json`）、
以 `.env` 开头的名称以及 `secrets`、`.ssh`、`.runtime` 等目录会触发阻塞。
例如 `auth/es.json` 可以用于登录页文案，`auth.json` 和 `.auth/` 则受限。
名称检查忽略大小写并使用 Unicode NFKC 归一化。普通目录链接可以使用。
路径检查无法发现改名、硬链接或普通文件中混入的敏感内容。

`--scope` 接受一个非空 JSON Pointer。路径 `/library/notice` 选中嵌套文案，
`/library.notice` 选中字面键。把键内的 `~` 写为 `~0`，把 `/` 写为 `~1`。
文件语法和重复键总是全量检查，内容只比较选中的节点及其子树。
基准范围允许字符串，以及由非空对象和字符串组成的树。数组、数字和空对象无法定义基准文案。

变量写作 `{{ name }}`，名称以英文字母或下划线开头，后续可包含英文字母、数字、
下划线、点和连字符。名称区分大小写，忽略两侧空白和出现顺序，每次引用都计数。
如基准有 `{{book}} / {{book}}`，目标只有 `{{book}}`，则 `missing` 包含一次 `book`。
其他花括号用法会提示人工核对。复数分支按实际对象键比较，不推算语言所需的分支。

## 差异

| 代码 | 处理 |
| --- | --- |
| `MISSING`、`EXTRA` | 核对目标缺少或多出的键。整组存在差异时先报告分组路径。 |
| `TYPE` | 检查同一位置是否都为对象或都为字符串。 |
| `EMPTY` | 基准或目标只有空白。 |
| `MARKER` | 核对完整的 `TODO`、`待翻译` 或 `Translation missing`，后者也匹配冒号后的说明且忽略大小写。 |
| `TEMPLATE` | 核对不成对的大括号、变量名及不支持的格式。 |
| `PLACEHOLDERS` | 对照 `missing` 和 `extra` 核对变量名及次数。 |

## 阻塞时

- `ARGUMENTS`、`INVALID_SCOPE`、`SCOPE_MISSING` 或 `SOURCE_SHAPE` 时检查参数和基准，
  单独运行 `node "$CHECK" --help` 查看用法。
- `JSON_FILE_REQUIRED`、`NOT_FILE`、`UNREADABLE` 或 `DUPLICATE_FILE` 时核对扩展名、
  读取权限和实际文件，避免文件链接和重复输入。
- `RESTRICTED_PATH` 时根据 `source` 或 `target[n]` 核对对应参数及目录链接。
  不打开可疑文件。重新选择确认过的文案文件后再检查全部目标。
- `INVALID_UTF8`、`INVALID_JSON`、`DUPLICATE_KEY` 或 `ROOT_OBJECT` 时先用本地编辑器检查文件。
- `TOO_LARGE` 或 `TOO_DEEP` 时改用较小且独立的文案文件。范围参数不会绕过文件限制。
- `INTERNAL_ERROR` 时用随附样例复查运行环境。反馈问题时只提供可公开的合成复现。

报告中会包含键路径和变量名。共享前先检查这些标识能否公开。

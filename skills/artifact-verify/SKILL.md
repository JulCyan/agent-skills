---
name: artifact-verify
description: 离线核对交付包、构建产物或回读副本。用于按已知 SHA-256 校验文件、逐字节比较两份文件、找出两个本地目录中缺失、多余或变更的文件。适合下载与部署后的内容复核，不执行下载、部署或签名验证。
---

# Artifact Verify

先确定哪份是已审阅的基准，哪份是独立取得的待查副本。缺少基准就询问可信文件、
目录或 SHA-256 的来源。不要从待查文件本身生成期望值，也不要按时间猜测版本。

仅检查已获准读取的本地交付物。输入应为静止、无凭据的普通文件或专用目录。
不执行、解压或上传内容，不遍历工作区、主目录或源码仓库来寻找副本。

## 先用示例验证安装

需要 Node.js 22.20+，无需安装第三方包。以下按项目内复制安装演示。
其它位置请把 `SKILL` 设为本文件所在目录，输入路径按当前工作目录解析。

```sh
SKILL="$PWD/.agents/skills/artifact-verify"
node "$SKILL/scripts/verify.mjs" --actual "$SKILL/assets/sample.txt" \
  --sha256 2660ff3847ca976956f3a020c3f5dfe1dfd9eed77a005c746d4927c8cb5d4b24
```

示例文件为 UTF-8 的 `sample build` 加一个 LF，预期 `MATCH`。

## 选择核对方式

已知摘要用上面的命令替换文件和 64 位十六进制 SHA-256。
有两份文件或两个目录时，选下列对应的一条运行。

```sh
node "$SKILL/scripts/verify.mjs" --expected ./reviewed.zip --actual ./received.zip
node "$SKILL/scripts/verify.mjs" --expected ./build --actual ./readback
```

- `MATCH`（0）表示文件字节一致，或目录中每个普通文件的相对路径及内容一致。
- `DIFFERENT`（1）表示已确认差异。目录以基准为准统计 `missing`、`extra`、`changed`
  和 `unchanged`。需要定位且可在当前环境显示文件名时追加 `--show-paths`。
- `BLOCKED`（2）表示无法完成核对。按 `reason` 处理，保留原件，不自动重试、修复或重新发布。

向用户说明基准、核对范围、结果和未验证事项。不要把本地字节一致升级为来源可信、
远端已发布或业务可用。需要定位差异、处理阻断或准备交付说明时读[核对与交接](references/handoff.md)。

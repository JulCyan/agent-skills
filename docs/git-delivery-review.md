# 用 Git 复盘一次交付

评审通过的提交在目标分支上找不到，可能是 rebase 或 squash 改写了提交。
即使能找到原提交，后续改动也可能撤销部分内容。复盘时分别回答三个问题。

1. 从目标提交能否沿父提交回到评审提交？
2. 评审涉及的路径，在目标版本还保留了哪些最终状态？
3. 目标版本还带入了哪些范围外的净变化？

## 固定三个版本

在同一仓库选定三个完整提交 ID。把选择依据和 ID 留在项目允许的位置，避免在复盘过程中反复解析会移动的分支名。

| 输入 | 选择方法 |
| --- | --- |
| `base` | 评审改动开始前的共同基线，必须是评审版和目标版的祖先或其自身 |
| `reviewed` | 实际完成评审的版本。评审后若有补交，单独列出 |
| `target` | 要核对的目标快照，例如某次集成完成时的提交。不要自动换成今天的分支末端 |

基线选得过早会混入其它工作，选得过晚会漏掉改动。若范围跨多条独立分支，逐项确定基线。
本地引用的时效和评审记录需另行确认。

## 在本地检查

从本仓库复制 [git-delivery-review.mjs](examples/git-delivery-review.mjs) 即可独立运行。
需要 Node.js 22.20+，以及支持 `--no-lazy-fetch` 的 Git。用 `git --help` 确认该选项。
以下命令从本仓库根目录运行。假设待查工作树已有三个合成示例标签，使用时替换为已确认的本地引用。

```sh
repo=../sample
base=$(git --no-lazy-fetch --no-replace-objects -C "$repo" rev-parse --verify 'refs/tags/before^{commit}') &&
reviewed=$(git --no-lazy-fetch --no-replace-objects -C "$repo" rev-parse --verify 'refs/tags/reviewed^{commit}') &&
target=$(git --no-lazy-fetch --no-replace-objects -C "$repo" rev-parse --verify 'refs/tags/integrated^{commit}') &&
node docs/examples/git-delivery-review.mjs --repo "$repo" \
  --base "$base" --reviewed "$reviewed" --target "$target"
```

示例要求本地工作树根目录和完整历史。它不下载对象、不切换分支、不查看暂存区或工作区改动。
脚本只输出状态、计数和提交关系，失败时用固定原因代替原始 Git 报错。
单次 Git 调用超过 30 秒或输出超过 16 MiB 时检查中止，请缩小到可独立评审的提交范围。
也可以直接运行 `node --test scripts/tests/git-delivery-review.test.mjs`，在临时仓库练习，无需准备标签。

## 如何判断

`reviewedIsAncestor` 只回答提交是否可达。另用两次树比较判断路径状态。
先取基线到评审版的净变化作为 `reviewedPaths`，再看评审版到目标版有哪些路径不同。
两组重叠的部分计为 `differingPaths`，评审范围内其余路径计为 `matchingPaths`。
第二组独有的路径计为 `extraPaths`。

| 状态 | 退出码 | 复核动作 |
| --- | --- | --- |
| `MATCH` | 0 | 路径状态一致。若原提交不可达，单独核对集成记录，保留来源未确认的结论 |
| `EXTRA_PATHS` | 1 | 评审范围一致。核对其它变更是否属于同一交付范围 |
| `DIFFERENCES` | 1 | 检查差异路径，区分撤销、后续修改和同一文件里的独立改动，同时查看额外路径数 |
| `INCOMPLETE` | 2 | 不作交付判断。先核对参数、Git 版本、对象是否可用、历史深度和基线。没有净变化时确认评审范围 |

例如，评审修改了手册和启动脚本。集成时另一项改动更新了手册的另一段，另加一份索引。
预期看到 `DIFFERENCES`，两条评审路径中一条一致、一条不同，另有一条额外路径。
若本地允许查看文件名，用以下命令列出两组差异。对交集中的手册复核具体段落，确认原修改是否保留。
只检查允许查看的内容，保留路径清单和原始差异在本地。

```sh
git --no-lazy-fetch --no-replace-objects -C "$repo" diff-tree -r --name-status --no-renames --ignore-submodules=none "$base" "$reviewed" --
git --no-lazy-fetch --no-replace-objects -C "$repo" diff-tree -r --name-status --no-renames --ignore-submodules=none "$reviewed" "$target" --
```

比较涵盖 Git 跟踪的内容和模式。改名按删除和新增两条路径计数，子模块只比较记录的提交。
中途变更后又恢复的路径不会计入净变化。相同的快照无法证明改动来源或业务效果。

## 交付记录

每个评审范围单独写一行。把测试、部署和运行验收的证据分开记录，缺项填“未验证”。

| 基线、评审、目标 | 提交可达性 | 评审范围内相符数与总数 | 额外路径数 | 差异原因与复核结论 | 独立验收与待办 |
| --- | --- | --- | --- | --- | --- |
| before、reviewed、integrated | 不可达 | 1 / 2 | 1 | 手册两处改动均保留，新增索引待确认范围 | 脚本运行未验证 |

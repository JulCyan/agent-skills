# 输入与交付指南

供准备图片和文案的人，以及执行同步的 Agent 使用。执行器处理 Shopify Files 的图片上传、
替换、默认 ALT 和多语言 ALT；图片制作、文案起草和翻译需要在同步前完成并确认。

## 交付哪些材料

| 材料 | 形式 | 何时需要 |
| --- | --- | --- |
| 图片清单与 ALT | CSV、XLSX、desired JSON，或可选的飞书／Lark Sheet | 每次都需要；只给图片目录不够 |
| 图片素材 | 本地目录或 ZIP；也可选择已授权的 Drive 资源 | 上传或替换图片时需要 |
| 执行范围 | [执行需求模板](../assets/request-template.md) | 每次确认店铺、语言、操作及验收范围 |
| 既有执行记录 | 明确的 `evidence.json` 路径，通过 `plan --state` 提供 | 无素材的纯 ALT 更新需要；也可用于避免重复上传 |

店铺配置由执行者依照 [配置合同](config-contract.md) 准备。内容提供者不用传递任何密钥。
真实素材、私有链接和运行记录保留在自己的项目或授权系统中，不提交到公开 Skill 仓库。

## 表格怎么填

复制 [CSV 模板](../assets/media-template.csv)。同一个表里包含普通上传、上传并改名、同名替换、
仅默认 ALT、仅补翻译、全量更新、仅图片七行示例，备注说明每行填法。
正式使用时保留表头、删除示例行，再填本次实际数据。示例中的同名图片用于演示不同场景，
不是一个待执行批次；不要把全部示例原样执行。无需按场景维护多份模板。

| 列名 | 必填 | 填写规则 |
| --- | --- | --- |
| `序号` | 建议填写 | 本批次内使用唯一、稳定的编号；复用 evidence 时保留匹配的原编号。省略时使用表格行号 |
| `source图片名` | 是 | 原文件／引用名称，含扩展名。新增且不改名时，直接填待上传文件名 |
| `target图片文件名` | 否 | 本次上传使用的文件名；留空表示沿用 source |
| `en`、`de`、`jp`、`fr` | 按需 | 对应语言的完整 ALT 文案，图片本身的文字不会由此改变 |
| `备注` | 否 | 给人看的说明，执行器忽略；不能用它指定操作或店铺范围 |

表头使用模板中的写法最稳妥。当前支持的语言为 `en`、`de`、`fr`、`ja`；`jp` 会映射为 `ja`。
不要同时填写 `jp` 和 `ja` 两列；其它语言当前不受支持。CSV／XLSX／Sheet 中单独的 `alt` 列会被忽略。

文件名与素材的大小写、扩展名必须一致，只填文件名，不填路径或 CDN URL。
source、target 可以相同；留空 target 不表示跳过上传。**如果 target 不同，素材包必须包含 target 同名文件。**
例如 `circle-old.svg → circle.svg` 要交付 `circle.svg`，只有 `circle-old.svg` 会报目标素材缺失。
这一步不会在素材包里自动重命名，也不会自动修改页面引用或删除旧文件。

每张图一行，同一批次不要重复 target 文件名（包括仅大小写不同的名称）。首个非空行就是表头，
不要在前面加说明或合并单元格。移除不属于本批次的数据行，不依赖表格筛选／隐藏状态来限制执行范围。
CSV 保存为 UTF-8；内容包含逗号、双引号或换行时使用标准 CSV 转义，建议通过表格软件导出。
XLSX 使用同样的列，多个工作表时明确 `--sheet-name`。

## ALT 与语言范围

- 使用店铺配置的 `primaryLocale` 对应列作为默认 ALT。例如主语言为 `de` 时取 `de` 列；不按店铺名称猜测。配置未指定时执行器默认 `en`，执行前应核对。
- 其它已选择且有内容的语言列进入翻译处理；执行器不会自动翻译或用另一语言补空值。
- 空单元格表示不请求更新该语言，不是清空已有 ALT。当前清单不能表达“把 ALT 清空”。
- 用 `--locales en,de` 等参数限定本批次语言；省略时会包含所有受支持且有内容的语言列。`--locales none` 完全排除 ALT 和翻译。
- 目标店未启用的翻译语言可能被跳过；按逐行 readback／报告判断，不把跳过说成翻译成功。

同一份输入的全部行会用于所有选中店铺。若不同店铺需要不同图片或不同操作范围，拆成独立清单和 plan。
需求模板中的范围由执行者转成参数；CLI 不直接读取该 Markdown 文件。

## 按操作场景准备

下表与 CSV 的七行示例对应。仅默认 ALT 的示例使用 en；主语言为 de 或 ja 时，分别填写 de 或 jp 列。

| 场景 | 表格与素材 | 执行时注意 |
| --- | --- | --- |
| 普通上传（1） | source 填素材名，target 留空；提供同名图片 | 按需填写 ALT；确认远端同名文件的处理方式 |
| 上传并改名（2） | source 填原名，target 填新名；素材已经使用新名 | 如页面需要换引用，另交外部主题流程；仅上传 Files 不代表页面已换图 |
| 同名替换（3） | source 填现有文件名，target 留空；提供同名的新图片 | 有既有 evidence 时传明确路径；plan 可能显示 upload 或 replace，不能只凭动作名判断远端有无同名文件 |
| 仅默认 ALT（4） | 文件名保持不变，只填主语言列；不交素材 | 必须提供可复用 evidence，选择对应 `--locales` |
| 仅补翻译（5） | 文件名保持不变，只填所需翻译列；不交素材 | 必须提供可复用 evidence，排除不需要更新的语言 |
| 全量更新（6） | 按文件名规则交素材，填写需要的语言列 | 检查 plan 是否只包含本次需要的图片、文件名、ALT 与翻译动作 |
| 仅图片（7） | 按文件名规则交素材 | 使用 `--locales none`，不把表里已有文案一起写入 |

**仅有“远端已存在图片”不足以生成无素材的首次 ALT 计划。** 当前 planner 不按文件名在线寻找图片；
还需要已有 evidence 中可复用的远端文件身份；输入和 evidence 都有序号时，store、目标文件名和序号需匹配。
没有时先说明缺项，不捏造记录，也不为了让 plan 通过而
加入素材并取得额外的上传／替换动作。恢复未完成的旧任务使用其明确 plan 和 `inspect`，不要另建计划绕过失败状态。

同名上传默认 duplicate policy 为 `REPLACE`，可能影响店铺中已引用该文件的页面。
不允许替换时，不应执行含 `file_replace_same_filename` 的计划；新建上传可使用
`--duplicate-policy ERROR` 拒绝同名冲突，但该参数不会阻止基于既有 file ID 的 replace 动作。
不要把“不发布主题”理解成图片替换没有页面影响。

## 素材如何打包

本地目录与 ZIP 二选一。只放本次相关的图片，不混入凭据、表格、系统隐藏文件或其它资料。
可以有子目录，但执行器按文件名匹配，子目录不能区分同名素材。整个包中的上传文件名应唯一，
不要使用符号链接。示例结构：

```text
media.csv
images/
  rectangle.svg
  circle.svg
```

支持的常见图片格式包括 PNG、JPEG、WebP、GIF、SVG；实际上传仍以 Shopify 接受的类型和限制为准。
示例图片是可公开分发的简单几何图形，不含品牌或业务内容。

如果选择协作平台输入，先按 [依赖合同](dependency-contract.md) 检查 adapter：
Sheet 需要明确链接／token 以及工作表名称或 ID；Drive 可提供资源 ZIP 的文件 token 或素材文件夹 token。
本地输入与 Sheet 输入二选一，素材来源也只选一种。无需为了本地 CSV 流程安装或登录协作平台。

## 本地练习与正式交付

在一个空白练习目录中，复制模板和配套图片，表格中仅保留表头及第 1、2 行上传示例。
不要覆盖已有材料，也不要编辑 Skill 安装副本。
`<skill-dir>` 替换为安装后的 Skill 路径：

```bash
cp "<skill-dir>/assets/media-template.csv" ./media.csv
cp -R "<skill-dir>/assets/example-images" ./images
```

将 [配置合同](config-contract.md) 中的合成配置示例保存到练习目录的 `stores.config.json`，
确认 `media.csv` 已只保留表头及序号 1、2 的示例后，运行以下本地命令。
这里只使用合成 `store-us`，不需要 Shopify 凭据，不运行 `--execute`：

```bash
<skill-dir>/scripts/shopify-media-sync.sh plan --input media.csv --source-root ./images --stores-config ./stores.config.json --stores store-us --locales en --out-dir .runtime/media-sync/example
<skill-dir>/scripts/shopify-media-sync.sh apply --plan .runtime/media-sync/example/plan.json --stores-config ./stores.config.json --format json
```

预期 plan 有两行、零规划错误；第二行使用 `circle.svg`，默认 ALT 取英文，不产生翻译动作。
这个例子不指定 template，只演示 Files 计划和 preview。
重复练习用新的输出目录。运行条件见依赖合同，本地练习成功不证明真实远端可执行。

正式交付时删除模板示例、填写实际数据、提供真实素材及执行需求，替换为自己的配置与范围后重新 plan。
有既有记录时显式传 `--state <evidence-path>`；不要自动选择最近一次记录。计划生成后核对
`summary.errors`、每行文件名、资源 SHA、stores、ALT 和 actions；preview 后的真实执行仍遵循
[Skill 标准流程](../SKILL.md)，需要针对当前计划确认。

## JSON 输入（供程序生成清单）

也可使用以下结构；`rows` 的每一项对应一张图。它是 desired JSON，不是 Shopify theme JSON。

```json
{
  "rows": [
    {
      "row_no": "1",
      "source_filename": "rectangle.svg",
      "target_filename": "rectangle.svg",
      "translations": {
        "en": "Blue rectangle on a white background",
        "de": "Blaues Rechteck auf weißem Hintergrund"
      }
    }
  ]
}
```

JSON 还支持显式 `alt` 字段，表示基础 ALT，不会按店铺主语言自动换成另一段文本。
多主语言店铺共用清单时优先按示例填写 `translations`，由配置选择主语言。

## 结果怎么验收

先看整体 `apply-summary.json` 和逐行 `report.csv`，失败、跳过和等待外部步骤分别说明，
再核对远端 readback 的文件名、图片与 ALT／翻译。结果状态定义见 [结果合同](result-contract.md)。

如果本次还要求页面验收，在指定页面和语言下检查图片展示及实际 `alt`；
Files 更新不能证明主题一定使用该文件或该 ALT。改名且指定 template 时的 `json_replace_needed`
由外部流程完成并提供匹配 receipt，`WAITING_EXTERNAL` 不能报告为完成。
本 Skill 不自动修改主题 JSON、发布主题或完成页面验收。

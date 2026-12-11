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

复制 [空白 CSV](../assets/media-template.csv)，保留表头，在下一行开始填写。
可参考 [全场景 CSV 总览](../assets/media-example.csv)：七类操作共九行，包含 en、de、jp 三种默认 ALT 示例。
总览用于对照填写，**不要整表执行**；各行需要的主语言、素材和 evidence 不同。
从下方场景表选择一份独立 CSV，或将需要的行复制到空白模板。
空白模板只有表头，填入至少一条有效记录后才能 plan。CSV 的备注也写明每个示例的前提，但不会自动设置 CLI 参数。

| 列名 | 必填 | 填写规则 |
| --- | --- | --- |
| `序号` | 建议填写 | 本批次内使用唯一、稳定的编号；复用 evidence 时保留原编号，不因删行而重新编号。省略时使用表格行号 |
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

下表的序号对应总览中的 `序号`。独立 CSV 保留同一行数据；链接中的示例使用合成素材，
正式使用时替换为自己的文件名和确认过的文案。`locales` 的多语言值在命令中用逗号分隔。

| 场景／序号 | 独立 CSV | 图片与 evidence | 主语言／语言范围及预期结果 |
| --- | --- | --- | --- |
| 普通上传／1 | [upload.csv](../assets/scenarios/upload.csv) | 提供 `rectangle.svg`；target 留空 | 主语言 en，`--locales en`；上传图片并写英文 ALT |
| 上传并改名／2 | [rename.csv](../assets/scenarios/rename.csv) | 提供 `circle.svg`，不是 source 的旧文件 | 主语言 en，`--locales en`；用新文件名上传并写英文 ALT，页面引用另处理 |
| 同名替换／3 | [replace.csv](../assets/scenarios/replace.csv) | 提供新版 `replacement.svg` 及匹配的既有 evidence | 主语言 en，`--locales en`；替换图片并更新英文 ALT |
| 仅默认 ALT（英文）／4 | [alt-en.csv](../assets/scenarios/alt-en.csv) | 不提供素材；需要匹配的既有 evidence | 主语言 en，`--locales en`；只改基础 ALT |
| 仅默认 ALT（德文）／5 | [alt-de.csv](../assets/scenarios/alt-de.csv) | 不提供素材；需要匹配的既有 evidence | 主语言 de，`--locales de`；德文写入基础 ALT，不是德文翻译 |
| 仅默认 ALT（日文）／6 | [alt-ja.csv](../assets/scenarios/alt-ja.csv) | 不提供素材；需要匹配的既有 evidence | 主语言 ja，填写 jp 列，`--locales jp`；日文写入基础 ALT |
| 仅补翻译／7 | [translation-fr.csv](../assets/scenarios/translation-fr.csv) | 不提供素材；需要匹配的既有 evidence；en 留空 | 主语言 en，`--locales fr`；只补法文翻译，基础 ALT 不动 |
| 全量更新／8 | [full-update.csv](../assets/scenarios/full-update.csv) | 提供 `composition.svg`；source 为原名，target 为新名 | 主语言 en，`--locales en,de,jp,fr`；图片、文件名、基础 ALT 和翻译一起处理，页面引用另处理 |
| 仅图片／9 | [image-only.csv](../assets/scenarios/image-only.csv) | 提供 `image-only.svg`；语言列全空 | `--locales none`；只上传图片，不更新已有 ALT 或翻译 |

同名替换示例用 evidence 明确定位现有文件；没有 evidence 时，plan 可能显示同名 upload，
仍可能按 duplicate policy 替换远端同名图片，不能只凭动作名判断远端有无文件。
如果替换图片时不想更新 ALT，也可以把第 3 类清单的语言范围设为 `none`。

**仅有“远端已存在图片”不足以生成无素材的首次 ALT 计划。** 当前 planner 不按文件名在线寻找图片；
还需要已有 evidence 中可复用的远端文件身份。复用时核对 store、目标文件名及序号；
输入和 evidence 都有序号时必须一致，删选行后不要重新编号。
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
```

支持的常见图片格式包括 PNG、JPEG、WebP、GIF、SVG；实际上传仍以 Shopify 接受的类型和限制为准。
示例图片是可公开分发的简单几何图形，不含品牌或业务内容。

如果选择协作平台输入，先按 [依赖合同](dependency-contract.md) 检查 adapter：
Sheet 需要明确链接／token 以及工作表名称或 ID；Drive 可提供资源 ZIP 的文件 token 或素材文件夹 token。
本地输入与 Sheet 输入二选一，素材来源也只选一种。无需为了本地 CSV 流程安装或登录协作平台。

## 本地练习与正式交付

在一个空白练习目录中，先用“普通上传”这一份 CSV 和对应图片练习；不要把场景总览当作输入。
不要覆盖已有材料，也不要编辑 Skill 安装副本。
`<skill-dir>` 替换为安装后的 Skill 路径：

```bash
cp "<skill-dir>/assets/scenarios/upload.csv" ./media.csv
mkdir ./images
cp "<skill-dir>/assets/example-images/rectangle.svg" ./images/
```

将 [配置合同](config-contract.md) 中的合成配置示例保存到练习目录的 `stores.config.json`，
然后运行以下本地命令。这里只使用合成 `store-us`，不需要 Shopify 凭据，不运行 `--execute`：

```bash
<skill-dir>/scripts/shopify-media-sync.sh plan --input media.csv --source-root ./images --stores-config ./stores.config.json --stores store-us --locales en --out-dir .runtime/media-sync/example
<skill-dir>/scripts/shopify-media-sync.sh apply --plan .runtime/media-sync/example/plan.json --stores-config ./stores.config.json --format json
```

预期 plan 有一行、零规划错误；文件为 `rectangle.svg`，默认 ALT 为英文，没有翻译动作。
这个例子不指定 template，只演示 Files 计划和 preview。
重复练习用新的输出目录。运行条件见依赖合同，本地练习成功不证明真实远端可执行。

其它上传场景同样先复制对应的独立 CSV 和所需图片到工作目录，再按场景表调整语言参数。
若资源是 ZIP，把 `--source-root ./images` 替换为 `--zip ./images.zip`，不要同时传两个来源。
同名替换增加 `--state <evidence-path>`；纯 ALT／翻译还要移除整个资源来源参数。
例如已准备好自己的德文 ALT 清单、主语言为 de 的店铺配置和既有 evidence 时：

```bash
<skill-dir>/scripts/shopify-media-sync.sh plan --input ./media.csv --state <evidence-path> --stores-config ./stores.config.json --stores <store-id> --locales de --out-dir .runtime/media-sync/alt-only
```

纯 ALT 示例不附带 `existing-*.svg` 或可用于真实执行的模拟 evidence；缺少自己的匹配记录时，
这些示例会产生规划错误，应先补齐前提，不能把错误示例标为可执行。

正式交付时填写空白模板、提供真实素材及执行需求，替换为自己的配置与范围后重新 plan。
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

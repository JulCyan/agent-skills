# 输入、类型与 recipe

所有 JSON 使用 `schemaVersion: 1`。未知字段、重复键、额外 JSON 文档、null 值、隐式类型
转换均拒绝；每份文档最大 16 MiB。空字符串、空列表与字段缺席不同，不表达删除。
以下 examples 可复制修改；它们不含真实店铺或凭据。

## Stores

见 [stores.json](../assets/examples/stores.json)。`id` 是选择名；`shopifyStore` 是不带域名的
myshopify handle；`apiVersion` 必须 `2026-10`；`auth.accessTokenEnv` 只放环境变量名。
`--stores` 必填，支持显式逗号列表或 `all`。`all` 是保留选择器，不能用作店铺 ID。
配置键名区分大小写。禁用、重复或未知的店铺 ID 会被拒绝。
远端身份取 canonical shop ID/domain、app ID、installation ID 和 scope，冻结到 plan。

## 显式值

见 [desired.json](../assets/examples/desired.json)。每条有唯一 `id`。

- `metafields[]`：`owner`、`namespace`、`key`、`type`，以及 `value` 或 `from` 二选一。
- `metaobjects[]`：`type`、`handle`，以及 `fields` 或 `from` 二选一。
  `fields` 是 key 到 `{type,value}` 的映射，只更新指定 key。
- `owner.kind` 为 `shop` 时不附选择器；product/collection/page 用精确 `handle`。
  variant 仅支持 `{kind:"variant",gid:"gid://shopify/ProductVariant/11",store:"store-a"}`。
- `byStore` 可在 owner/reference locator 上逐店覆盖；覆盖不能换 kind，可换 handle，
  或使用该店明确的 GID+store。元对象目标在 entry 的 `byStore` 中覆盖 type/handle。
- `app--`、`shopify--`、`$` 保留前缀拒绝；未知 owner、文件、混合引用和客户/订单不支持。

缺失默认阻断；`--on-missing create` 只在已有兼容 definition 时创建值或 entry。
定义未知、必填字段缺失、现有类型不匹配、未支持的 validation 均在 plan 阻断。
已有无 definition 的 metafield 可按其当前受支持类型更新。

## 类型能力表

| Shopify 类型 | JSON 输入 | 规范化与约束 |
| --- | --- | --- |
| single_line_text_field / multi_line_text_field | string | 单行不含换行；不隐式 trim |
| url | string | 仅 HTTP(S)，有 host、无 userinfo |
| boolean | boolean | 不接受字符串 `"true"` |
| number_integer | number | 精确十进制；范围 ±9007199254740991 |
| number_decimal | number | 至多 13 位整数、9 位小数；去无意义零 |
| date / date_time | string | ISO 日期 / 带时区 RFC3339；时间转 UTC，保留小数秒 |
| color | string | #RRGGBB，转小写 |
| json | JSON object/array/scalar，非 null | 键排序，精确数字规范化；不经 float64 |
| list.single_line_text_field / url / number_integer / number_decimal / date / date_time / color | array | 保序；数字输入原生 number，API wire 为字符串数组 |
| product_reference / variant_reference / collection_reference / page_reference / metaobject_reference | locator | 逐目标店解析，验证资源种类 |
| 上述 reference 的 list 类型 | locator array | 保序、检查引用 definition 和列表长度 |

文本支持 min/max（Unicode 字符数）、regex（Go RE2 子集）、choices；数值支持 min/max、
max_precision；列表支持 list.min/list.max 及受支持的元素约束。不能解析的校验阻断，
不把本地校验当作 Shopify 业务校验的替代品。完整类型集中的其他类型暂不支持。

## 引用与源复制

引用的 `value` 使用 locator，例如 `{"kind":"product","handle":"mug"}`。
引用本清单中的元对象 entry 使用 `{"ref":"faq"}`，执行器先完成该 entry，验证后绑定该店 ID。
依赖必须无环、同店；缺失或不唯一目标阻断。

metafield `from` 示例：

```json
{"store":"store-a","owner":{"kind":"product","handle":"mug"},"namespace":"custom","key":"care"}
```

metaobject `from` 示例：`{"store":"store-a","type":"faq","handle":"shipping"}`；同时明确
`fieldKeys:["answer"]`，可用 `fieldMap:{"answer":"reply"}` 改目标字段名。重复映射拒绝。
源身份、选定字段的值和读取时间随计划冻结。一个源资源只读一次，多个复制项只保存所选字段的并集。
apply/reconcile 不重读源。目标对象保留完整的写前快照，用于检测未选字段被改动。
源引用先解析逻辑 handle/type，再在目标店解析。variant 无可靠通用 handle，必须在顶层
`referenceMap` 提供源 GID 到带 `byStore` 的目标 locator 映射；缺少映射或跨店 GID 拒绝。
同源同目标资源拒绝，避免把业务复制误当 no-op。

例如，把店 A 的配送说明复制到店 B 已有的 FAQ，保留其他字段。将以下内容保存为
`copy.json`，用 `--stores store-b --input ./copy.json` 生成计划。配置须包含源店和目标店。

```json
{
  "schemaVersion": 1,
  "metaobjects": [{
    "id": "shipping-faq",
    "type": "faq",
    "handle": "shipping",
    "from": {"store": "store-a", "type": "faq", "handle": "shipping"},
    "fieldKeys": ["answer"]
  }]
}
```

## 软件版本 recipe

见 [software-version.json](../assets/examples/software-version.json)：字段、channel、platform、
`versionPattern` 与 `filenamePattern` 全部由输入定义，没有硬编码的字段、平台或版本段数。

```sh
"$SKILL_DIR/scripts/custom-data-sync.sh" plan --stores-config ./stores.json \
  --input ./software-version.json --stores store-a --out ./version-run \
  --recipe software-version --channel stable --platform windows --version 4.2.0
```

`--platform all` 选择 channel 内全部平台；未传这些参数不启用 recipe。recipe 与普通记录
不能混在同一输入。当前 URL 必须存在且匹配完整文件名；只替换命名捕获 `(?P<version>...)`，
目录、query 与 fragment 保持原样。版本须完整匹配规则，不作全局字符串替换。
结果仍是普通 metafield operation，复用同一预检、CAS、apply、readback 和 recovery。

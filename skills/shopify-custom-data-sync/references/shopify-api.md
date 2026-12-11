# Shopify 版本与并发合同

固定 GraphQL Admin `2026-10`，每次核对 `X-Shopify-API-Version`，不能静默 fallback。
查询文档位于 `scripts/custom-data-sync-go/internal/syncer/operations.graphql`，由 Shopify
schema validator 校验。HTTP endpoint 只从合法 myshopify handle 构造，不接受任意 URL；
禁止重定向；请求 30 秒超时，读取响应最多 16 MiB。只读节流最多重试两次，写请求不重试。

## 两种资源

| 资源 | 写入 API | 并发合同 |
| --- | --- | --- |
| metafield | metafieldsSet | 更新带当前 compareDigest；创建显式 null；冲突须新计划 |
| metaobject | metaobjectUpsert，metaobject.fields | 完整 before 即时比较 + partial patch + 回读；没有原子 CAS |

第一版每个 metafield mutation 仅一项，天然低于 25 项上限；序列化请求超过 10 MiB 拒绝。
这使每项 intent、接受和回读的归因清晰；不声称吞吐性能。跨 mutation/店铺无共同事务。

元对象绝不使用 `values` 参数，因为它会清除未传字段；更新只传选中 fields，不传 status。
新建启用 publishable 的 entry 显式 DRAFT；现有 status 与未选字段回读验证不变。
这无法封闭读与写之间的竞态：另一个写者仍可能在期间改变选中字段，而后被覆盖。
`--require-cas` 阻断元对象写入；不能把验证成功宣传成 CAS。

## 权限与定义

Identity 读取 shop 与 currentAppInstallation。产品/variant/collection 写入需要 write_products，
page 接受 write_content 或 write_online_store_pages，metaobject 需要
read/write_metaobjects，定义读取需要 read_metaobject_definitions。metafield 权限按 owner
计算。配置只指定已有 token 环境变量，不授予新权限或管理访问令牌。
计划冻结实际 scopes 并在预览、执行、回读重新校验；权限变化须重做计划。

definitions 只读。不执行 schema migration 或 access/status 发布。未知验证 fail closed；
更复杂的 Shopify 约束仍以服务端校验为最终依据，userErrors 不触发自动重试。

## 官方依据

- [metafieldsSet](https://shopify.dev/docs/api/admin-graphql/2026-10/mutations/metafieldsSet)：CAS、25 项与 payload 限制。
- [metaobjectUpsert](https://shopify.dev/docs/api/admin-graphql/2026-10/mutations/metaobjectUpsert)：fields 局部更新与 values 替换差异。
- [Metaobject](https://shopify.dev/docs/api/admin-graphql/2026-10/objects/Metaobject)：stable 无 compareDigest。
- [类型能力](https://shopify.dev/docs/apps/build/metafields/list-of-data-types)：整数/小数范围与 wire 格式。

本地测试全部使用合成 snapshot、fake adapter 和隔离 HTTP transport，不查询真实店铺。
发布前的本地测试与 API schema 校验不能替代授权店铺上的运行验收和前台展示验收。

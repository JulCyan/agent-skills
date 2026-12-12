## ADDED Requirements

### Requirement: 模板示例可独立使用
公开文档、规格和测试 SHALL 使用合成模板键，保留真实解析规则与路径断言。

#### Scenario: 校验含数字和下划线的合法键
- **WHEN** 使用 `product.example2` 和 `product.example2_alt` 运行模板解析测试
- **THEN** 两者均映射到同名 JSON 资源，模拟适配器只选中指定资源

#### Scenario: 在独立项目中检查安装结果
- **WHEN** 经 npx skills 发现并复制安装后从另一目录查看帮助
- **THEN** 安装副本可用，不创建同步计划，无远端写入或恢复操作

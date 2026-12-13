## ADDED Requirements

### Requirement: 模板顺序引用有效的 Section
执行器 SHALL 拒绝空的 `sections`、非对象的 Section 和未定义的顺序引用。

#### Scenario: 来源或后续目标引用缺失的 Section
- **WHEN** 来源或任一目标的 `order` 含有未在 `sections` 定义的键
- **THEN** 计划失败，不生成可执行计划，不写入任何主题

#### Scenario: 已定义的 Section 尚未进入顺序
- **WHEN** 目标包含有效 Section 但顺序未列出该项
- **THEN** 仍可在 Section 模式按原有规则插入，保留其余内容

#### Scenario: 安装后运行
- **WHEN** npx skills 发现并复制安装后在独立目录运行本地校验
- **THEN** 无需店铺配置即可验证上述规则，不生成远端操作或改变已有恢复约束

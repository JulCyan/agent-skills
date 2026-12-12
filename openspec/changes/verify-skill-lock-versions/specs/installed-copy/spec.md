## ADDED Requirements

### Requirement: 按项目锁版本验证副本
校验器 SHALL 对 v1 和 v2 锁使用各自的摘要算法，且不得修改输入。

#### Scenario: 独立项目复制安装
- **WHEN** 两个版本的 npx skills 在不同项目中复制安装后从外部目录运行校验器
- **THEN** 两者均返回 MATCH，编辑被校验内容后返回 DRIFT

#### Scenario: 版本和摘要不对应
- **WHEN** 有效摘要只匹配另一版本的算法
- **THEN** 返回 DRIFT，不静默改用另一算法

### Requirement: 不可验证与内容漂移分开报告
校验器 SHALL 在未知版本、摘要缺失、路径异常或无法读取时返回 NEEDS_SETUP。

#### Scenario: 未知版本
- **WHEN** 项目锁的版本不在支持范围
- **THEN** 不猜测算法，不重装或访问远端

#### Scenario: 路径指向安装目录外
- **WHEN** Skill 名包含路径组件，或复制安装包含符号链接
- **THEN** 拒绝校验且不读取链接指向的文件

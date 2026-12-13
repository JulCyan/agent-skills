## ADDED Requirements

### Requirement: 副本校验拒绝敏感输入
副本校验器 SHALL 在读取安装内容前拒绝已识别的敏感名称和本地运行目录。

#### Scenario: 两版锁下的意外文件
- **WHEN** 复制安装的内容出现敏感文件或敏感目录中的普通文件
- **THEN** 返回 NEEDS_SETUP 和退出码 2，不输出路径、内容或摘要，不改写项目锁

#### Scenario: 正常副本
- **WHEN** npx skills 发现并复制安装后在其他目录校验
- **THEN** 未改变的副本仍返回 MATCH，普通内容被修改后返回 DRIFT，不发生远端写入

### Requirement: 公开扫描覆盖敏感父目录
扫描器 SHALL 在请求文件内容或索引对象之前识别敏感目录。

#### Scenario: 普通文件位于受限目录内
- **WHEN** 路径中间一段符合敏感名称规则
- **THEN** 工作区和索引报告脱敏的阻断规则，不读取该文件或请求对应对象

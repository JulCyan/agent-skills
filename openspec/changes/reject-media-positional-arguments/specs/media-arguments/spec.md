## ADDED Requirements

### Requirement: 仅接受完整解析的媒体命令
媒体执行器 SHALL 在任何命令处理、状态读写和外部调用之前拒绝多余的位置参数。
错误 SHALL 不回显未解析的内容。

#### Scenario: 误把关闭执行的值写成独立参数
- **WHEN** 对显式计划调用 `apply` 并传入 `--execute false`
- **THEN** 命令非零退出，提示预览用法，不进入执行或预览，不写本地记录或远端资源

#### Scenario: 位置参数截断后续选项
- **WHEN** 在具名参数之间夹入额外的词，或在参数结束标记后传入值
- **THEN** 整条命令被拒绝，剩余内容不出现在诊断中

#### Scenario: 安装副本正常预览
- **WHEN** npx skills 发现并复制安装后，从其它目录省略执行开关或使用 `--execute=false`
- **THEN** 仍执行预览，原有显式执行与恢复流程不变

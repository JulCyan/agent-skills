## ADDED Requirements

### Requirement: 独立安装和只读执行
Skill SHALL 由 npx skills 发现并复制安装，从任意调用目录读取显式指定的本地交付物。

#### Scenario: 在临时项目安装
- **WHEN** 使用者从安装目录之外的工作目录核对两个相同内容的文件
- **THEN** 返回 MATCH 和退出码 0，不写文件或访问远端

### Requirement: 精确比较内容
执行器 SHALL 支持可信文件、目录或已知 SHA-256 三种基准。

#### Scenario: 核对已知摘要
- **WHEN** 文件 SHA-256 与显式摘要不符
- **THEN** 返回 DIFFERENT 和退出码 1，不将读失败归为差异

#### Scenario: 核对回读目录
- **WHEN** 目录包含缺失、多余、修改和未变文件
- **THEN** 分别给出数量，任何差异均返回 DIFFERENT，默认不展示文件名或内容

#### Scenario: 本地定位差异
- **WHEN** 使用者明确要求显示路径
- **THEN** 仅列出有上限、排序稳定的相对差异路径并报告截断

### Requirement: 无法核对时停止
执行器 SHALL 对非法参数、无效输入或不完整检查返回 BLOCKED 和退出码 2。

#### Scenario: 输入不能独立比对
- **WHEN** 输入指向同一对象、嵌套目录、空文件集、链接、敏感文件或特殊文件
- **THEN** 拒绝给出匹配结论，提示恢复所需条件，不执行修复或自动重试

## ADDED Requirements

### Requirement: 输入模板可从 Skill 入口发现
Skill SHALL 向内容提供者提供相对链接可达的单份 CSV 模板、填写指南、合成示例素材和执行需求模板。
CSV SHALL 在同一表中展示普通上传、上传并改名、同名替换、仅默认 ALT、仅补翻译、全量更新和仅图片七种填法，不按场景拆分文件。

#### Scenario: 使用者尚未准备输入
- **WHEN** 使用者请求同步但没有提供表格、资源或执行范围
- **THEN** Agent 根据指南列出本次缺少的材料，提供模板，不猜测范围或直接执行

### Requirement: 填写规则与现有执行器一致
指南 SHALL 明确必填字段、文件名匹配、语言列、空值含义、改名与纯 ALT 的前提。

#### Scenario: 上传改名文件
- **WHEN** 表格的 source 与 target 文件名不同
- **THEN** 指南要求素材包提供 target 同名文件，并说明主题引用替换由外部流程负责

#### Scenario: 没有素材的 ALT 更新
- **WHEN** 使用者只交付 ALT 表格
- **THEN** Agent 请求明确的既有 evidence 路径；没有时说明前提未满足，不把上传授权用于替代

### Requirement: 安装后的示例可独立规划
公开示例 SHALL 随 `npx skills` copy-install 分发，且可从 Skill 目录之外生成固定计划与 preview。

#### Scenario: 使用合成示例
- **WHEN** 从安装副本复制示例表格和图片，在独立 cwd 使用合成 store 配置执行 plan 与 preview
- **THEN** 计划包含预期文件名与 ALT，规划错误为零，且不执行 Shopify mutation

### Requirement: 公开交付不依赖组织内部资料
模板和指南 SHALL 使用通用角色、合成素材与配置示例，不包含内部文档链接、真实资源标识或运行 evidence。

#### Scenario: 安装者没有协作平台账户
- **WHEN** 安装者选择本地 CSV 与图片目录
- **THEN** 无需访问任何私有文档或协作平台即可了解填写方式并生成本地计划

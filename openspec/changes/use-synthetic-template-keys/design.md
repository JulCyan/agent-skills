# 设计

用 `product.example2` 演示数字后缀，用 `product.example2_alt` 演示数字和下划线。
从参数解析到 `templates/<key>.json` 的断言保持一致。测试和文档随 Skill 分发，
运行代码、外部依赖及 Release 不变。沿用现有公开扫描，在进程环境中临时补充词表，
不在仓库保存额外清单。

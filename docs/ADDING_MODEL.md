# 新增或更新模型

1. 在对应 `relay/channel/<provider>/constants.go` 更新渠道可用模型。
2. 在 `constant/official_model_catalog.go` 更新官方模型目录和能力信息。
3. 如涉及默认倍率或缓存行为，更新 `setting/ratio_setting/`。
4. 如模型带 reasoning、thinking 或图像后缀，更新 `setting/reasoning/` 或 `setting/model_setting/`。
5. 添加表驱动测试，覆盖标准名称、别名、后缀和不支持的输入。

模型名称、下线时间、API version 和能力结论应引用厂商官方文档，避免仅根据第三方聚合站推断。

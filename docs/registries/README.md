---
doc_id: GL-IAM-GOV-002
title: 注册表与生成投影治理
version: 1.0.0
status: draft
owner: 架构负责人
approver: null
baseline: b90e114
upstream: [GL-IAM-ENG-001]
downstream: [GL-IAM-REQ-001, GL-IAM-ARC-001, GL-IAM-OPS-001]
related: [contracts/registries, scripts/gen_registry_md.py, scripts/check-registry-sync.py, docs/generated]
classification: internal
---

# 注册表与生成投影治理

| 版本 | 日期 | 编制/修改角色 | 修改说明 | 评审/批准 |
|---|---|---|---|---|
| 1.0.0 | 2026-12-13 | 架构负责人 | 重建注册表导航与生成层职责 | 待评审 |

## 机器可读事实源

`contracts/registries/` 是错误码、权限、环境变量、状态机、事件、限流、缓存、SLO、数据生命周期、引用完整性、开放项和安全就绪度等治理事实的机器可读来源。文档需要这些数值或清单时，引用对应 YAML 与 `docs/generated/` 渲染结果，不维护第二份手工表。

新增或修改路由、权限、错误码、环境变量、表、枚举和开放项时，必须在同一变更中更新事实源及消费代码，并运行：

```bash
python3 scripts/check-registry-sync.py --strict
python3 scripts/gen_registry_md.py --check
python3 scripts/check-generated-zero-diff.sh
```

开放项只有在实现、测试或正式裁决满足 `close_condition` 后才能关闭。GaussDB、KingbaseES、MySQL 及外部厂商能力不得因文档重写或 DDL 可生成而改变状态。

## 渲染层

`docs/generated/` 中的注册表 Markdown 由 `scripts/gen_registry_md.py` 生成，`docs/generated/database/` 由 `scripts/gen_database_dictionary.py` 从声明式 Schema 生成，`docs/traceability-matrix.md` 由 `scripts/gen_traceability.py` 生成。上述文件均禁止手改。

需要调整展示结构时修改生成器及其测试，再重新生成全部投影。生成物零差异检查用于发现“事实源已变、文档未更新”和“手工修改生成物”两类漂移。

## 与 ADR、需求和文档 ID 的区别

- REQ 编号回答需要什么行为，定义在 `docs/requirements/`。
- AC 编号回答如何验收，定义在 `docs/acceptance-criteria.md`。
- ADR 编号回答为何选择某项技术或边界，定义在 `docs/adr/`。
- OPEN 编号记录尚未满足关闭条件的缺口，定义在 `contracts/registries/open-items.yaml`。
- `GL-IAM-*` 是文档身份，不替代上述任何编号。

完整关联由 [RTM](../traceability-matrix.md) 展示；文档元数据中的 `related` 负责文档与需求、AC、ADR、OPEN 和代码路径之间的导航。

# interfaces/

deploy-executor 契约（v1）由 ops 实现接入：本系统 provides `{interface: deploy-executor, version: v1, impl: ops}`，
ops 集 = deploy / healthprobe / version / logs（⊇ 契约 op 集，interface.md 规则 3）。
契约权威归 core_system（interfaces 契约面），本仓只落 impl 侧 connector 与 provider 台账。

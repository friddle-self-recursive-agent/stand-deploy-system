---
name: stand-deploy-system-goal
docType: Goal
scope: stand-deploy-system
ownerRefs: [{kind: ServiceDesc, name: stand-deploy-system}]
---
# Goal — stand-deploy-system

## intent

统一部署执行器：stand 体系内所有「把东西部署/重启/查健康/看日志」的动作收敛到本系统一个入口。本系统管理全部外部 provider（k8s / docker / ssh / pve），provider 带 `system_group` 管理分组（inner-services / cloud-test / proxmox / infra），凭据一律引用式取值、零明文入库。

## acceptance

- A1. deploy：对任一纳管 target 执行部署/重启，返回结果并可追溯（一次调用→一次执行记录）。
- A2. healthprobe：只读判据，不改任何远端状态；对每 target 给出可达/健康结论。
- A3. version：版本回读——对任一已部署单元读回当前运行版本，与期望版本对账。
- A4. logs：日志读取（供 devops 关注过滤），只读、可按容器/单元过滤。
- A5. 红线：任何私钥/密码不进仓（provider 只允许 `secret:` 引用式取值）。

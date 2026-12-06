---
name: stand-deploy-system-desc
docType: Desc
scope: stand-deploy-system
ownerRefs: [{kind: ServiceDesc, name: stand-deploy-system}]
---
# Desc — stand-deploy-system

## overview

统一部署执行器。向下纳管真实 targets（k8s 集群、docker 主机、ssh 主机、proxmox），向上提供 deploy-executor 契约四 op：deploy（部署/重启）、healthprobe（只读判据）、version（版本回读）、logs（日志读取，供 devops 关注过滤）。

## boundaries

**是**：部署动作的统一入口 + 外部 provider 台账管理。
**不是**：不做 CI 构建（归 OneDev）、不做镜像构建/存储（registry 是外部 provider）、不做业务编排。

## targets 分组台账（真实实测数据）

### 组 inner-services

| target | 说明 |
|---|---|
| kube-inner | 集群 apiserver `https://<node-ip>:6443`，入口经 `<jump-host>:6443` piko 隧道；单节点 `code27-nvidia-build`；kubectl 需 toleration control-plane |
| 中枢机 <jump-host> | hostname `inner-service`，`ssh root@<jump-host> -p 2222` key 登录；dockerd 在本机；OneDev 6610；registry 后端 `deployment-host:5555`（匿名推拉） |

### 组 cloud-test（暂名，均可 ssh）

| target | 说明 |
|---|---|
| zhtest | `root@<ssh-zhtest-host>:2222`，hostname `iZt4n4ptpcajl7lb7sg1muZ` |
| zh | `root@<ssh-zh-host>:2222`，hostname `iZwz9az3estdco8rm3oon9Z`；注意 22 端口拒绝、必须 2222 |
| pressure | `root@<ssh-pressure-host>:2222`，hostname `test000001`；同样必须 2222 |

### 组 proxmox

| target | 说明 |
|---|---|
| pve | `root@<pve-host>`，hostname `pve`；pvesh/qm 可用；key 登录 |

### 网络 provider（组 infra）

| target | 说明 |
|---|---|
| proxy | 代理 `<proxy-host>:7890` |
| registry | 镜像 `registrylanbk.service.code27.cn`（后端 `deployment-host:5555`，匿名推拉） |

## constraints

- 凭据零明文：地址可写明，私钥/密码一律 `secret:<path>` 引用（provider.md：明文永不入库）。
- kube-inner 走 piko 隧道入口时 kubectl 必须带 control-plane toleration。
- zh / pressure 仅 2222 端口可达（22 拒绝）。
- pve 仅内网可达（<pve-host>）。
- `serviceGroup` / `system_group` 均为管理分组纯展示属性，实现面禁止读其做路由/调度决策（servicedesc.md §3.1）。

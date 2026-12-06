# stand-deploy-system

统一部署执行器：stand 体系内所有「部署/重启/查健康/版本回读/看日志」动作收敛到一个入口；
管理全部外部 provider（k8s / docker / ssh / pve / 网络），provider 带 `system_group` 管理分组，
凭据一律 `secret:` 引用式取值——**零明文红线：任何私钥/密码不进仓**。

## 结构

```
system.yaml                 # ServiceDesc（serviceGroup: inner-services，纯展示分组）
docs/{goal,desc}.md         # 目标 + 描述（含真实 targets 台账）
objects/providers/          # 每个 target 一份 Provider（引用式取值）
objects/connector-ops/      # k8s / docker / ssh / pve 四份 ConnectorOps+WorkService
connectors/{k8s,docker,ssh,pve}/  # Go OpsConnector 实现（cli 通道 argv 全 op 落地；http declared-deferred）
cmd/deployctl/              # CLI binary，子命令与 op 一一对应
docs/connector.md           # Ops cli|http 双通道决策表（规则 11）
interfaces/README.md        # deploy-executor 契约说明
```

## targets 台账（真实实测数据）

### inner-services

| target | 值 |
|---|---|
| kube-inner | apiserver `https://<node-ip>:6443`，入口经 `<jump-host>:6443` piko 隧道；单节点 `code27-nvidia-build`；kubectl 需 toleration control-plane |
| 中枢机 | `<jump-host>`（hostname inner-service），`ssh root@<jump-host> -p 2222` key 登录；dockerd 本机；OneDev 6610；registry 后端 `deployment-host:5555` 匿名推拉 |

### cloud-test（暂名，均可 ssh）

| target | 值 |
|---|---|
| zhtest | `root@<ssh-zhtest-host>:2222`（hostname iZt4n4ptpcajl7lb7sg1muZ） |
| zh | `root@<ssh-zh-host>:2222`（hostname iZwz9az3estdco8rm3oon9Z） |
| pressure | `root@<ssh-pressure-host>:2222`（hostname test000001） |

### proxmox

| target | 值 |
|---|---|
| pve | `root@<pve-host>`（hostname pve），pvesh/qm 可用，key 登录 |

### infra（网络 provider）

| target | 值 |
|---|---|
| proxy | 代理 `<proxy-host>:7890` |
| registry | `registrylanbk.service.code27.cn`（后端 `deployment-host:5555`，匿名推拉） |

## 已知限制

- kube-inner 需 toleration control-plane（单节点即 control-plane）。
- zh / pressure 仅 2222 端口可达（22 拒绝）。
- pve 仅内网可达（<pve-host>）。
- 十二个 op 全部 cli 通道真实落地（docs/connector.md 决策表）；http 通道 declared-deferred 显式报错。
- k8s-logs follow=true 显式拒绝（拉取式读日志，不阻塞调用方）；docker-exec 为 sh -c 非交互，TTY 会话留待 http pod。
- cli 入口：`go build ./cmd/deployctl && deployctl <op> [flags]`（kubeconfig/ssh 目标经环境变量注入，零明文）。

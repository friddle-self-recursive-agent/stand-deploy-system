# connector.md — ConnectorOps cli|http 通道决策

规则 11（Ops 双通道）：每个 op 逐一决策 cli|http，本仓默认 **cli**（binary 子命令 argv，
不经本地 shell）；仅当 op 需要**常驻连接/流式推送/交互式长会话**时才升级 http（http pod）。
凡 http 通道尚未落地者，调用一律显式报 `ErrHTTPDeferred`，不静默降级。

## 通道决策表

| 域 | op | 通道 | 理由 | 实现载体 |
|---|---|---|---|---|
| k8s | k8s-apply | cli | 单次请求-响应（apply→stdout 确认），无常驻需求；kubectl argv 足够 | `kubectl --kubeconfig apply -f` |
| k8s | k8s-get | cli | 纯查询一次返回；json/yaml 输出即结果 | `kubectl --kubeconfig get -o` |
| k8s | k8s-logs | cli | devops 拉取式读日志（tail/since 分页），非持续推送；follow=true 显式拒绝（会阻塞调用方）——若未来需要实时流式 follow 再升级 http pod websocket | `kubectl logs --tail/--since` |
| k8s | k8s-rollout | cli | status/undo/restart 均为单次命令；status 等待期内一次长连接足够，无需服务端常驻 | `kubectl rollout status/undo/restart` |
| docker | docker-ps | cli | 一次列表查询 | `ssh … docker ps --format '{{json .}}'` |
| docker | docker-logs | cli | 拉取式读日志（--tail），同 k8s-logs 理由 | `ssh … docker logs --tail` |
| docker | docker-restart | cli | 单次动作返回容器名 | `ssh … docker restart <c>` |
| docker | docker-exec | cli | 单条命令批量执行场景够用；**交互式 TTY 会话**属流式/长连接，落地时才走 http pod（当前声明不支持 TTY，`sh -c` 非交互） | `ssh … docker exec <c> sh -c` |
| ssh | ssh-run | cli | 单次命令执行 | `ssh -p <port> user@host <cmd>` |
| ssh | ssh-ping | cli | 连通探针一次往返 | `ssh … true` |
| pve | pve-qm-list | cli | 一次列表查询 | `ssh root@203.0.113.7 qm list` |
| pve | pve-qm-status | cli | 一次状态查询 | `ssh root@203.0.113.7 qm status <vmid>` |

## http 通道升级判据（未来落地时启用）

1. 需要服务端**常驻**目标连接（复用会话降低握手成本）且 cli 每次握手开销不可接受；
2. 需要**流式推送**（日志 follow、事件订阅）；
3. 需要**交互式长会话**（exec TTY）。

满足其一才升级；升级 op 需在本表标注通道与载体，并在 ConnectorOps `spec.config.mode` 同步。

## 凭据红线

任何私钥/密码不进仓：kubeconfig 路径（`KUBECONFIG_PATH`）、ssh 私钥路径（`*_SSH_KEYFILE`）、
目标地址端口（`*_SSH_HOST/PORT/USER`）一律环境变量/Provider secret 引用式注入，实现侧零明文。
目标连不通（BatchMode key 拒绝、ConnectTimeout 15s、kubectl exit≠0）一律显式报错，不造假数据。

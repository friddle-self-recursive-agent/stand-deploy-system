# providers/

真实 targets 的 Provider 声明（每个 target 一份）。凭据零明文红线：地址可写明，私钥/密码一律 `secret:<path>` 引用式取值（concepts/provider.md——明文永不入库）。

| provider | systemGroup | spec.kind | target |
|---|---|---|---|
| kube-inner | inner-services | k8s | https://<node-ip>:6443（隧道入口 <jump-host>:6443） |
| inner-dockerd | inner-services | docker | <jump-host>:2222 |
| zhtest | cloud-test | ssh | root@<ssh-zhtest-host>:2222 |
| zh | cloud-test | ssh | root@<ssh-zh-host>:2222（22 拒绝） |
| pressure | cloud-test | ssh | root@<ssh-pressure-host>:2222（仅 2222） |
| pve | proxmox | generic | root@<pve-host> |
| proxy | infra | network | http://<proxy-host>:7890 |
| registry | infra | generic | registrylanbk.service.code27.cn |

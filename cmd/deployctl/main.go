// deployctl —— stand-deploy-system 统一部署执行器 CLI。
// 子命令与 ConnectorOps op 一一对应（connectops-k8s/docker/ssh/pve 四域，cli 通道为主）：
//
//	k8s-apply / k8s-get / k8s-logs / k8s-rollout        （kubectl argv，kubeconfig 经 KUBECONFIG_PATH 注入）
//	docker-ps / docker-logs / docker-restart / docker-exec（ssh+docker argv，目标经 DOCKER_SSH_* 注入）
//	ssh-run / ssh-ping                                    （ssh argv，目标经 SSH_* 注入或 --host）
//	pve-qm-list / pve-qm-status                           （ssh+qm argv，目标经 PVE_SSH_* 注入）
//
// 结果写 stdout；任何失败（参数非法/目标不可达）写 stderr 并 exit 1——不造假数据。
// 通道默认 cli（--channel http 显式报 declared-deferred 错误，见 docs/connector.md）。
package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"strings"

	"github.com/friddle-self-recursive-agent/stand-deploy-system/connectors/docker"
	"github.com/friddle-self-recursive-agent/stand-deploy-system/connectors/k8s"
	"github.com/friddle-self-recursive-agent/stand-deploy-system/connectors/pve"
	"github.com/friddle-self-recursive-agent/stand-deploy-system/connectors/ssh"
)

// opEntry 一个子命令的装配：flag 绑定 + 执行。
type opEntry struct {
	bind   func(fs *flag.FlagSet) (invoke func(ctx context.Context, channel string) ([]byte, error))
	params func() any // 供 usage 打印参数说明
}

func fatalf(format string, a ...any) {
	fmt.Fprintf(os.Stderr, "deployctl: "+format+"\n", a...)
	os.Exit(1)
}

// channelOf 统一取 --channel（默认 cli；http declared-deferred 由各 connector 显式报错）。
func channelOf(fs *flag.FlagSet) string {
	ch := fs.Lookup("channel")
	if ch == nil {
		return "cli"
	}
	return ch.Value.String()
}

func main() {
	if len(os.Args) < 2 {
		usage()
		os.Exit(2)
	}
	op := os.Args[1]
	entry, ok := ops[op]
	if !ok {
		if op == "-h" || op == "--help" || op == "help" {
			usage()
			return
		}
		fatalf("未知子命令 %q（可用：%s）", op, strings.Join(opNames(), " "))
	}
	fs := flag.NewFlagSet(op, flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	fs.String("channel", "cli", "通道 cli|http（http=declared-deferred 显式报错）")
	invoke := entry.bind(fs)
	if err := fs.Parse(os.Args[2:]); err != nil {
		os.Exit(2)
	}
	out, err := invoke(context.Background(), channelOf(fs))
	if err != nil {
		fatalf("%s 失败: %v", op, err)
	}
	os.Stdout.Write(out)
	if len(out) > 0 && out[len(out)-1] != '\n' {
		fmt.Println()
	}
}

func opNames() []string {
	names := make([]string, 0, len(ops))
	for k := range ops {
		names = append(names, k)
	}
	// 字典序输出，稳定 usage
	for i := 1; i < len(names); i++ {
		for j := i; j > 0 && names[j] < names[j-1]; j-- {
			names[j], names[j-1] = names[j-1], names[j]
		}
	}
	return names
}

func usage() {
	fmt.Fprint(os.Stderr, `deployctl —— stand-deploy-system 部署执行器 CLI

用法: deployctl <op> [flags]

k8s（kubeconfig 经 KUBECONFIG_PATH/KUBECONFIG 注入）:
  k8s-apply    -manifest <inline yaml> | -file <path> [-namespace ns] [-context ctx]
  k8s-get      -resource <res[/name]> [-namespace ns] [-output json|yaml|wide|name] [-context ctx]
  k8s-logs     -name <pod|deploy/x> [-kind deployment] [-namespace ns] [-container c] [-tail n] [-since d]
  k8s-rollout  -resource <deploy/x> [-action status|undo|restart] [-namespace ns]

docker（目标经 DOCKER_SSH_HOST/PORT/USER/KEYFILE 注入或 flags）:
  docker-ps        [-host h] [-port p] [-user u] [-keyfile f] [-all]
  docker-logs      -container c [-tail n] [ssh flags]
  docker-restart   -container c [ssh flags]
  docker-exec      -container c -command 'cmd' [ssh flags]

ssh（目标经 SSH_HOST/PORT/USER/KEYFILE 注入或 flags；port 默认 2222）:
  ssh-run      -command 'cmd' [-host h] [-port p] [-user u] [-keyfile f]
  ssh-ping     [-host h] [-port p] [-user u] [-keyfile f]

pve（目标经 PVE_SSH_HOST/PORT/USER/KEYFILE 注入或 flags；默认 root@203.0.113.7）:
  pve-qm-list    [ssh flags]
  pve-qm-status  -vmid <id> [ssh flags]

公共: -channel cli|http（http=declared-deferred 显式报错）
`)
}

var ops = map[string]opEntry{
	// ---- k8s ----
	"k8s-apply": {bind: func(fs *flag.FlagSet) func(context.Context, string) ([]byte, error) {
		var p k8s.Params
		fs.StringVar(&p.Manifest, "manifest", "", "inline manifest 文本")
		fs.StringVar(&p.File, "file", "", "manifest 文件路径")
		fs.StringVar(&p.Namespace, "namespace", "default", "namespace")
		fs.StringVar(&p.Context, "context", "", "kube context")
		return func(ctx context.Context, ch string) ([]byte, error) {
			return k8s.InvokeConfig(ctx, ch, "k8s-apply", p)
		}
	}},
	"k8s-get": {bind: func(fs *flag.FlagSet) func(context.Context, string) ([]byte, error) {
		var p k8s.Params
		fs.StringVar(&p.Resource, "resource", "", "资源（可带名，如 deploy/cored）")
		fs.StringVar(&p.Namespace, "namespace", "default", "namespace")
		fs.StringVar(&p.Output, "output", "json", "输出格式 json|yaml|wide|name")
		fs.StringVar(&p.Context, "context", "", "kube context")
		return func(ctx context.Context, ch string) ([]byte, error) {
			return k8s.InvokeConfig(ctx, ch, "k8s-get", p)
		}
	}},
	"k8s-logs": {bind: func(fs *flag.FlagSet) func(context.Context, string) ([]byte, error) {
		var p k8s.Params
		fs.StringVar(&p.Name, "name", "", "pod 名或 deploy/<name>")
		fs.StringVar(&p.Kind, "kind", "", "目标类型提示 pod|deployment")
		fs.StringVar(&p.Namespace, "namespace", "default", "namespace")
		fs.StringVar(&p.Container, "container", "", "容器名")
		fs.StringVar(&p.Tail, "tail", "", "末尾行数")
		fs.StringVar(&p.Since, "since", "", "时间范围")
		fs.StringVar(&p.Context, "context", "", "kube context")
		return func(ctx context.Context, ch string) ([]byte, error) {
			return k8s.InvokeConfig(ctx, ch, "k8s-logs", p)
		}
	}},
	"k8s-rollout": {bind: func(fs *flag.FlagSet) func(context.Context, string) ([]byte, error) {
		var p k8s.Params
		fs.StringVar(&p.Resource, "resource", "", "目标（如 deploy/cored）")
		fs.StringVar(&p.Action, "action", "status", "status|undo|restart")
		fs.StringVar(&p.Namespace, "namespace", "default", "namespace")
		fs.StringVar(&p.Context, "context", "", "kube context")
		return func(ctx context.Context, ch string) ([]byte, error) {
			return k8s.InvokeConfig(ctx, ch, "k8s-rollout", p)
		}
	}},
	// ---- docker ----
	"docker-ps": {bind: func(fs *flag.FlagSet) func(context.Context, string) ([]byte, error) {
		var p docker.Params
		bindDockerSSH(fs, &p)
		fs.BoolVar(&p.All, "all", false, "含停止容器（docker ps -a）")
		return func(ctx context.Context, ch string) ([]byte, error) {
			return docker.InvokeConfig(ctx, ch, "docker-ps", p)
		}
	}},
	"docker-logs": {bind: func(fs *flag.FlagSet) func(context.Context, string) ([]byte, error) {
		var p docker.Params
		bindDockerSSH(fs, &p)
		fs.StringVar(&p.Container, "container", "", "容器名")
		fs.StringVar(&p.Tail, "tail", "", "末尾行数")
		return func(ctx context.Context, ch string) ([]byte, error) {
			return docker.InvokeConfig(ctx, ch, "docker-logs", p)
		}
	}},
	"docker-restart": {bind: func(fs *flag.FlagSet) func(context.Context, string) ([]byte, error) {
		var p docker.Params
		bindDockerSSH(fs, &p)
		fs.StringVar(&p.Container, "container", "", "容器名")
		return func(ctx context.Context, ch string) ([]byte, error) {
			return docker.InvokeConfig(ctx, ch, "docker-restart", p)
		}
	}},
	"docker-exec": {bind: func(fs *flag.FlagSet) func(context.Context, string) ([]byte, error) {
		var p docker.Params
		bindDockerSSH(fs, &p)
		fs.StringVar(&p.Container, "container", "", "容器名")
		fs.StringVar(&p.Command, "command", "", "容器内命令")
		return func(ctx context.Context, ch string) ([]byte, error) {
			return docker.InvokeConfig(ctx, ch, "docker-exec", p)
		}
	}},
	// ---- ssh ----
	"ssh-run": {bind: func(fs *flag.FlagSet) func(context.Context, string) ([]byte, error) {
		var p ssh.Params
		bindSSH(fs, &p)
		fs.StringVar(&p.Command, "command", "", "远端命令")
		return func(ctx context.Context, ch string) ([]byte, error) {
			return ssh.InvokeConfig(ctx, ch, "ssh-run", p)
		}
	}},
	"ssh-ping": {bind: func(fs *flag.FlagSet) func(context.Context, string) ([]byte, error) {
		var p ssh.Params
		bindSSH(fs, &p)
		return func(ctx context.Context, ch string) ([]byte, error) {
			return ssh.InvokeConfig(ctx, ch, "ssh-ping", p)
		}
	}},
	// ---- pve ----
	"pve-qm-list": {bind: func(fs *flag.FlagSet) func(context.Context, string) ([]byte, error) {
		var p pve.Params
		bindPVE(fs, &p)
		return func(ctx context.Context, ch string) ([]byte, error) {
			return pve.InvokeConfig(ctx, ch, "pve-qm-list", p)
		}
	}},
	"pve-qm-status": {bind: func(fs *flag.FlagSet) func(context.Context, string) ([]byte, error) {
		var p pve.Params
		bindPVE(fs, &p)
		fs.StringVar(&p.VMID, "vmid", "", "虚拟机 id")
		return func(ctx context.Context, ch string) ([]byte, error) {
			return pve.InvokeConfig(ctx, ch, "pve-qm-status", p)
		}
	}},
}

func bindDockerSSH(fs *flag.FlagSet, p *docker.Params) {
	fs.StringVar(&p.Host, "host", "", "ssh 主机（缺省 DOCKER_SSH_HOST）")
	fs.StringVar(&p.Port, "port", "", "ssh 端口（缺省 DOCKER_SSH_PORT，再缺省 22）")
	fs.StringVar(&p.User, "user", "", "ssh 用户（缺省 DOCKER_SSH_USER，再缺省 root）")
	fs.StringVar(&p.KeyFile, "keyfile", "", "私钥路径（缺省 DOCKER_SSH_KEYFILE）")
}

func bindSSH(fs *flag.FlagSet, p *ssh.Params) {
	fs.StringVar(&p.Host, "host", "", "ssh 主机（缺省 SSH_HOST）")
	fs.StringVar(&p.Port, "port", "", "ssh 端口（缺省 SSH_PORT，再缺省 2222）")
	fs.StringVar(&p.User, "user", "", "ssh 用户（缺省 SSH_USER，再缺省 root）")
	fs.StringVar(&p.KeyFile, "keyfile", "", "私钥路径（缺省 SSH_KEYFILE）")
}

func bindPVE(fs *flag.FlagSet, p *pve.Params) {
	fs.StringVar(&p.Host, "host", "", "ssh 主机（缺省 PVE_SSH_HOST，再缺省 203.0.113.7）")
	fs.StringVar(&p.Port, "port", "", "ssh 端口（缺省 PVE_SSH_PORT，再缺省 22）")
	fs.StringVar(&p.User, "user", "", "ssh 用户（缺省 PVE_SSH_USER，再缺省 root）")
	fs.StringVar(&p.KeyFile, "keyfile", "", "私钥路径（缺省 PVE_SSH_KEYFILE）")
}

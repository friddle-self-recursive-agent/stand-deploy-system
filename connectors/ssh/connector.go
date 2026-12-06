// Package ssh —— connectops-ssh：ssh 主机工具调用域 OpsConnector。
// cli 通道=ssh argv（key 登录，BatchMode 不经本地 shell）；http 通道 declared-deferred
// 显式报错（决策见 docs/connector.md：单次命令执行无常驻/流式需求）。
// key 一律 Provider secret 引用式取值（环境变量注入），实现侧零明文。
// 实测台账（cloud-test 组均仅 2222 可达）：zhtest root@<ssh-zhtest-host>:2222、
// zh root@<ssh-zh-host>:2222（22 端口拒绝）、pressure root@<ssh-pressure-host>:2222。
package ssh

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"strings"
)

// TypeName 注册名。
const TypeName = "connectops-ssh"

// Version 实现版本。
const Version = "0.2.0"

// ChannelCLI / ChannelHTTP 双通道标识。
const (
	ChannelCLI  = "cli"
	ChannelHTTP = "http"
)

// ErrHTTPDeferred http 通道声明未落地（显式报错）。
var ErrHTTPDeferred = errors.New("connectops-ssh: http 通道 declared-deferred（本版仅 cli=ssh argv）")

// Params op 入参。
type Params struct {
	Command string `json:"command,omitempty"` // ssh-run 远端命令（目标机 shell 执行）
	Host    string `json:"host,omitempty"`    // 缺省经 SSH_HOST 注入
	Port    string `json:"port,omitempty"`    // 缺省 2222 / SSH_PORT（cloud-test 组仅 2222 可达）
	User    string `json:"user,omitempty"`    // 缺省 root / SSH_USER
	KeyFile string `json:"keyFile,omitempty"` // 私钥路径，缺省 SSH_KEYFILE；部署侧注入，零明文
}

// Validate 参数校验。
func (p Params) Validate(op string) error {
	switch op {
	case "ssh-run":
		if p.Command == "" {
			return fmt.Errorf("ssh-run 需要 command")
		}
	}
	return nil
}

// Ops op 集（⊆ WorkService ssh-hosts.tools 声明）。
func Ops() []string {
	return []string{"ssh-run", "ssh-ping"}
}

func hasOp(op string) bool {
	for _, o := range Ops() {
		if o == op {
			return true
		}
	}
	return false
}

// Invoke 执行一次 op（配置经环境变量注入；SSH_CHANNEL 决定通道，默认 cli）。
func Invoke(op string, p Params) ([]byte, error) {
	return InvokeConfig(context.Background(), ChannelFromEnv(), op, p)
}

// ChannelFromEnv 通道选择：SSH_CHANNEL，默认 cli。
func ChannelFromEnv() string {
	if v := os.Getenv("SSH_CHANNEL"); v != "" {
		return v
	}
	return ChannelCLI
}

// targetFrom 解析 host/port/user/keyFile：Params 优先，缺省环境变量注入，再缺省组约定值。
func targetFrom(p Params) (host, port, user, keyFile string) {
	host = p.Host
	if host == "" {
		host = os.Getenv("SSH_HOST")
	}
	port = p.Port
	if port == "" {
		port = os.Getenv("SSH_PORT")
	}
	if port == "" {
		port = "2222" // cloud-test 组约定端口（22 拒绝）
	}
	user = p.User
	if user == "" {
		user = os.Getenv("SSH_USER")
	}
	if user == "" {
		user = "root"
	}
	keyFile = p.KeyFile
	if keyFile == "" {
		keyFile = os.Getenv("SSH_KEYFILE")
	}
	return host, port, user, keyFile
}

// InvokeConfig 显式配置执行（cli 通道=ssh argv；http 通道显式报错）。
func InvokeConfig(ctx context.Context, channel, op string, p Params) ([]byte, error) {
	if !hasOp(op) {
		return nil, fmt.Errorf("op %s 不在 %s 声明集 %v", op, TypeName, Ops())
	}
	if err := p.Validate(op); err != nil {
		return nil, err
	}
	switch channel {
	case ChannelCLI:
		host, port, user, keyFile := targetFrom(p)
		if host == "" {
			return nil, fmt.Errorf("%s: host 未指定（Params.host 或环境变量 SSH_HOST）", op)
		}
		if _, err := strconv.Atoi(port); err != nil {
			return nil, fmt.Errorf("%s: port 非法 %q", op, port)
		}
		remote := "true" // ssh-ping：只读连通探针
		if op == "ssh-run" {
			remote = p.Command
		}
		argv := []string{"-o", "BatchMode=yes", "-o", "ConnectTimeout=15", "-p", port}
		if keyFile != "" {
			argv = append(argv, "-i", keyFile)
		}
		argv = append(argv, user+"@"+host, remote)
		var stdout, stderr bytes.Buffer
		cmd := exec.CommandContext(ctx, "ssh", argv...)
		cmd.Stdout = &stdout
		cmd.Stderr = &stderr
		if err := cmd.Run(); err != nil {
			msg := strings.TrimSpace(stderr.String())
			if msg == "" {
				msg = err.Error()
			}
			return nil, fmt.Errorf("%s: ssh 失败: %s", op, msg)
		}
		if stdout.Len() > 0 {
			return stdout.Bytes(), nil
		}
		return stderr.Bytes(), nil
	case ChannelHTTP:
		return nil, ErrHTTPDeferred
	default:
		return nil, fmt.Errorf("未知通道 %q（仅支持 cli|http）", channel)
	}
}

// Package pve —— connectops-pve：Proxmox VE 工具调用域 OpsConnector。
// cli 通道=ssh root@host qm ...（qm list / qm status，argv 拼装）；http 通道 declared-deferred
// 显式报错（决策见 docs/connector.md）。凭据一律 Provider secret 引用式取值，实现侧零明文。
// 实测台账：root@203.0.113.7（hostname pve），pvesh/qm 可用，key 登录，仅内网可达。
package pve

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
const TypeName = "connectops-pve"

// Version 实现版本。
const Version = "0.2.0"

// ChannelCLI / ChannelHTTP 双通道标识。
const (
	ChannelCLI  = "cli"
	ChannelHTTP = "http"
)

// ErrHTTPDeferred http 通道声明未落地（显式报错）。
var ErrHTTPDeferred = errors.New("connectops-pve: http 通道 declared-deferred（本版仅 cli=ssh+qm argv）")

// Params op 入参。
type Params struct {
	VMID    string `json:"vmid,omitempty"`    // pve-qm-status 目标虚拟机 id
	Host    string `json:"host,omitempty"`    // 缺省 PVE_SSH_HOST（默认 203.0.113.7）
	Port    string `json:"port,omitempty"`    // 缺省 PVE_SSH_PORT（默认 22）
	User    string `json:"user,omitempty"`    // 缺省 root / PVE_SSH_USER
	KeyFile string `json:"keyFile,omitempty"` // 缺省 PVE_SSH_KEYFILE；部署侧注入，零明文
}

// Validate 参数校验。
func (p Params) Validate(op string) error {
	if op == "pve-qm-status" {
		if p.VMID == "" {
			return fmt.Errorf("pve-qm-status 需要 vmid")
		}
		if _, err := strconv.Atoi(p.VMID); err != nil {
			return fmt.Errorf("pve-qm-status: vmid 非法 %q（需整数）", p.VMID)
		}
	}
	return nil
}

// Ops op 集（⊆ WorkService pve.tools 声明）。
func Ops() []string {
	return []string{"pve-qm-list", "pve-qm-status"}
}

func hasOp(op string) bool {
	for _, o := range Ops() {
		if o == op {
			return true
		}
	}
	return false
}

// Invoke 执行一次 op（配置经环境变量注入；PVE_CHANNEL 决定通道，默认 cli）。
func Invoke(op string, p Params) ([]byte, error) {
	return InvokeConfig(context.Background(), ChannelFromEnv(), op, p)
}

// ChannelFromEnv 通道选择：PVE_CHANNEL，默认 cli。
func ChannelFromEnv() string {
	if v := os.Getenv("PVE_CHANNEL"); v != "" {
		return v
	}
	return ChannelCLI
}

// targetFrom 解析 ssh 目标：Params 优先，缺省环境变量，再缺省台账约定值。
func targetFrom(p Params) (host, port, user, keyFile string) {
	host = p.Host
	if host == "" {
		host = os.Getenv("PVE_SSH_HOST")
	}
	if host == "" {
		host = "203.0.113.7"
	}
	port = p.Port
	if port == "" {
		port = os.Getenv("PVE_SSH_PORT")
	}
	if port == "" {
		port = "22"
	}
	user = p.User
	if user == "" {
		user = os.Getenv("PVE_SSH_USER")
	}
	if user == "" {
		user = "root"
	}
	keyFile = p.KeyFile
	if keyFile == "" {
		keyFile = os.Getenv("PVE_SSH_KEYFILE")
	}
	return host, port, user, keyFile
}

// InvokeConfig 显式配置执行（cli 通道=ssh+qm argv；http 通道显式报错）。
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
		if _, err := strconv.Atoi(port); err != nil {
			return nil, fmt.Errorf("%s: port 非法 %q", op, port)
		}
		remote := []string{"qm", "list"}
		if op == "pve-qm-status" {
			remote = []string{"qm", "status", p.VMID}
		}
		sshArgs := []string{"-o", "BatchMode=yes", "-o", "ConnectTimeout=15", "-p", port}
		if keyFile != "" {
			sshArgs = append(sshArgs, "-i", keyFile)
		}
		sshArgs = append(sshArgs, user+"@"+host)
		sshArgs = append(sshArgs, remote...)
		var stdout, stderr bytes.Buffer
		cmd := exec.CommandContext(ctx, "ssh", sshArgs...)
		cmd.Stdout = &stdout
		cmd.Stderr = &stderr
		if err := cmd.Run(); err != nil {
			msg := strings.TrimSpace(stderr.String())
			if msg == "" {
				msg = err.Error()
			}
			return nil, fmt.Errorf("%s: ssh qm 失败: %s", op, msg)
		}
		return stdout.Bytes(), nil
	case ChannelHTTP:
		return nil, ErrHTTPDeferred
	default:
		return nil, fmt.Errorf("未知通道 %q（仅支持 cli|http）", channel)
	}
}

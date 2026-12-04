// Package ssh —— connectops-ssh：ssh 主机工具调用域 OpsConnector 骨架。
// 本版 cli 通道=ssh argv（key 登录）；http 通道 declared-deferred 显式报错。
// key 一律 Provider secret 引用式取值（环境变量注入），实现侧零明文。
// 实测台账（cloud-test 组均仅 2222 可达）：zhtest root@<ssh-host-2>:2222、
// zh root@<ssh-host-3>:2222（22 端口拒绝）、pressure root@<ssh-host-1>:2222。
package ssh

import (
	"context"
	"errors"
	"fmt"
)

// TypeName 注册名。
const TypeName = "connectops-ssh"

// Version 实现版本。
const Version = "0.1.0"

// ChannelCLI / ChannelHTTP 双通道标识。
const (
	ChannelCLI  = "cli"
	ChannelHTTP = "http"
)

// ErrHTTPDeferred http 通道声明未落地（显式报错）。
var ErrHTTPDeferred = errors.New("connectops-ssh: http 通道 declared-deferred（本版仅 cli=ssh argv）")

// Params op 入参。
type Params struct {
	Command string `json:"command,omitempty"`
	Host    string `json:"host,omitempty"`
	Port    string `json:"port,omitempty"`
}

// Validate 参数校验（骨架）。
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
	return InvokeConfig(context.Background(), ChannelCLI, op, p)
}

// InvokeConfig 显式配置执行（骨架：协议实现待落地轮）。
func InvokeConfig(ctx context.Context, channel, op string, p Params) ([]byte, error) {
	if !hasOp(op) {
		return nil, fmt.Errorf("op %s 不在 %s 声明集 %v", op, TypeName, Ops())
	}
	if err := p.Validate(op); err != nil {
		return nil, err
	}
	switch channel {
	case ChannelCLI:
		// TODO(落地轮): ssh -p <port> root@<host> -- <command>（key 经环境变量注入）
		return nil, fmt.Errorf("connectops-ssh %s(cli): ssh argv 实现待落地轮", op)
	case ChannelHTTP:
		return nil, ErrHTTPDeferred
	default:
		return nil, fmt.Errorf("未知通道 %q（仅支持 cli|http）", channel)
	}
}

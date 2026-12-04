// Package pve —— connectops-pve：Proxmox VE 工具调用域 OpsConnector 骨架。
// 本版 cli 通道=pvesh argv（key 登录，仅内网可达）；http 通道 declared-deferred 显式报错。
// 凭据一律 Provider secret 引用式取值（环境变量注入），实现侧零明文。
// 实测台账：root@203.0.113.7（hostname pve），pvesh/qm 可用。
package pve

import (
	"context"
	"errors"
	"fmt"
)

// TypeName 注册名。
const TypeName = "connectops-pve"

// Version 实现版本。
const Version = "0.1.0"

// ChannelCLI / ChannelHTTP 双通道标识。
const (
	ChannelCLI  = "cli"
	ChannelHTTP = "http"
)

// ErrHTTPDeferred http 通道声明未落地（显式报错）。
var ErrHTTPDeferred = errors.New("connectops-pve: http 通道 declared-deferred（本版仅 cli=pvesh argv）")

// Params op 入参。
type Params struct {
	VMID string `json:"vmid,omitempty"`
}

// Validate 参数校验（骨架）。
func (p Params) Validate(op string) error {
	if op == "pve-qm-status" && p.VMID == "" {
		return fmt.Errorf("pve-qm-status 需要 vmid")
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
		// TODO(落地轮): pvesh get /nodes/<node>/qemu[/<vmid>/status/current]（argv，key 经环境变量注入）
		return nil, fmt.Errorf("connectops-pve %s(cli): pvesh argv 实现待落地轮", op)
	case ChannelHTTP:
		return nil, ErrHTTPDeferred
	default:
		return nil, fmt.Errorf("未知通道 %q（仅支持 cli|http）", channel)
	}
}

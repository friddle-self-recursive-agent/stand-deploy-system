// Package docker —— connectops-docker：docker 主机工具调用域 OpsConnector 骨架。
// 本版 cli 通道=ssh root@host -p port docker ...（argv 拼装，不经 shell）；http 通道 declared-deferred。
// ssh key 一律 Provider secret 引用式取值（环境变量注入），实现侧零明文。
// 实测台账：中枢机 203.0.113.12:2222（hostname inner-service），dockerd 本机，OneDev 6610。
package docker

import (
	"context"
	"errors"
	"fmt"
)

// TypeName 注册名。
const TypeName = "connectops-docker"

// Version 实现版本。
const Version = "0.1.0"

// ChannelCLI / ChannelHTTP 双通道标识（http 本版 declared-deferred）。
const (
	ChannelCLI  = "cli"
	ChannelHTTP = "http"
)

// ErrHTTPDeferred http 通道声明未落地（显式报错）。
var ErrHTTPDeferred = errors.New("connectops-docker: http 通道 declared-deferred（本版仅 cli=ssh+docker argv）")

// Params op 入参。
type Params struct {
	Container string `json:"container,omitempty"`
	Tail      string `json:"tail,omitempty"`
	Command   string `json:"command,omitempty"`
	Image     string `json:"image,omitempty"`
}

// Validate 参数校验（骨架）。
func (p Params) Validate(op string) error {
	switch op {
	case "docker-logs", "docker-restart", "docker-exec":
		if p.Container == "" {
			return fmt.Errorf("%s 需要 container", op)
		}
	}
	return nil
}

// Ops op 集（⊆ WorkService inner-dockerd.tools 声明）。
func Ops() []string {
	return []string{"docker-ps", "docker-logs", "docker-restart", "docker-exec"}
}

func hasOp(op string) bool {
	for _, o := range Ops() {
		if o == op {
			return true
		}
	}
	return false
}

// Invoke 执行一次 op（配置经环境变量注入；DOCKER_CHANNEL 决定通道，默认 cli）。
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
		// TODO(落地轮): ssh root@host -p port -- docker ps/logs/restart/exec（argv 拼装，key 经环境变量注入）
		return nil, fmt.Errorf("connectops-docker %s(cli): ssh+docker argv 实现待落地轮", op)
	case ChannelHTTP:
		return nil, ErrHTTPDeferred
	default:
		return nil, fmt.Errorf("未知通道 %q（仅支持 cli|http）", channel)
	}
}

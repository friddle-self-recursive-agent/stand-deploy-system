// Package k8s —— connectops-k8s：k8s 集群工具调用域 OpsConnector 骨架。
// 定义与代码同仓（connector.md 规则 12）；本版 cli 通道=kubectl/ssh argv（经 piko 隧道入口），
// http 通道 declared-deferred：显式报错，不静默降级。
// kubeconfig 一律 Provider secret 引用式取值（环境变量注入），实现侧零明文。
// 实测台账：apiserver https://203.0.113.200:6443（隧道入口 203.0.113.12:6443），
// 单节点 code27-nvidia-build，kubectl 必须带 control-plane toleration。
package k8s

import (
	"context"
	"errors"
	"fmt"
)

// TypeName 注册名。
const TypeName = "connectops-k8s"

// Version 实现版本。
const Version = "0.1.0"

// ChannelCLI / ChannelHTTP 双通道标识（http 本版 declared-deferred）。
const (
	ChannelCLI  = "cli"
	ChannelHTTP = "http"
)

// ErrHTTPDeferred http 通道声明未落地（显式报错）。
var ErrHTTPDeferred = errors.New("connectops-k8s: http 通道 declared-deferred（本版仅 cli=kubectl/ssh argv）")

// Params op 入参（schema 见 objects/connector-ops/connectops-k8s.yaml tools.params）。
type Params struct {
	Manifest  string `json:"manifest,omitempty"`
	Namespace string `json:"namespace,omitempty"`
	Resource  string `json:"resource,omitempty"`
	Container string `json:"container,omitempty"`
	Tail      string `json:"tail,omitempty"`
	Image     string `json:"image,omitempty"`
}

// Validate 参数校验（骨架：具体判据随协议实现落地）。
func (p Params) Validate(op string) error {
	switch op {
	case "k8s-apply":
		if p.Manifest == "" {
			return fmt.Errorf("k8s-apply 需要 manifest")
		}
	case "k8s-get", "k8s-logs", "k8s-rollout":
		if p.Resource == "" {
			return fmt.Errorf("%s 需要 resource", op)
		}
	}
	return nil
}

// Ops op 集（⊆ WorkService kube-inner.tools 声明）。
func Ops() []string {
	return []string{"k8s-apply", "k8s-get", "k8s-logs", "k8s-rollout"}
}

func hasOp(op string) bool {
	for _, o := range Ops() {
		if o == op {
			return true
		}
	}
	return false
}

// Invoke 执行一次 op（配置经环境变量注入；K8S_CHANNEL 决定通道，默认 cli）。
func Invoke(op string, p Params) ([]byte, error) {
	return InvokeConfig(context.Background(), ChannelFromEnv(), op, p)
}

// ChannelFromEnv 通道选择（骨架：K8S_CHANNEL，默认 cli）。
func ChannelFromEnv() string { return ChannelCLI }

// InvokeConfig 显式配置执行（骨架：协议实现待落地轮，cli 通道走 kubectl/ssh argv）。
func InvokeConfig(ctx context.Context, channel, op string, p Params) ([]byte, error) {
	if !hasOp(op) {
		return nil, fmt.Errorf("op %s 不在 %s 声明集 %v", op, TypeName, Ops())
	}
	if err := p.Validate(op); err != nil {
		return nil, err
	}
	switch channel {
	case ChannelCLI:
		// TODO(落地轮): kubectl --kubeconfig=<secret 引用注入> argv 经 ssh 隧道执行
		return nil, fmt.Errorf("connectops-k8s %s(cli): kubectl argv 实现待落地轮", op)
	case ChannelHTTP:
		return nil, ErrHTTPDeferred
	default:
		return nil, fmt.Errorf("未知通道 %q（仅支持 cli|http）", channel)
	}
}

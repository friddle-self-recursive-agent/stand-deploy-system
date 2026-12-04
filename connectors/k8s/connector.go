// Package k8s —— connectops-k8s：k8s 集群工具调用域 OpsConnector 骨架。
// 定义与代码同仓（connector.md 规则 12）；本版 cli 通道=kubectl/ssh argv（经 piko 隧道入口），
// http 通道 declared-deferred：显式报错，不静默降级。
// kubeconfig 一律 Provider secret 引用式取值（环境变量注入），实现侧零明文。
// 实测台账：apiserver https://203.0.113.200:6443（隧道入口 203.0.113.12:6443），
// 单节点 code27-nvidia-build，kubectl 必须带 control-plane toleration。
package k8s

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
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
	Name      string `json:"name,omitempty"` // k8s-logs 目标：pod 名 / deploy/<name> / deployment/<name>（app-label 自动解析）
	Kind      string `json:"kind,omitempty"` // k8s-logs 目标类型提示：pod（默认）| deployment（按 app=<name> 解析）
	Resource  string `json:"resource,omitempty"`
	Container string `json:"container,omitempty"`
	Tail      string `json:"tail,omitempty"`
	Since     string `json:"since,omitempty"`
	Follow    bool   `json:"follow,omitempty"`
	Context   string `json:"context,omitempty"`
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
		if p.Resource == "" && p.Name == "" {
			return fmt.Errorf("%s 需要 resource（或 name）", op)
		}
	}
	if op == "k8s-logs" && p.Follow {
		// 本版 cli 通道 follow 会阻塞调用方（devops 拉取式读日志），显式拒绝。
		return fmt.Errorf("k8s-logs: follow=true 会阻塞调用方，本版仅支持 follow=false")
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
		switch op {
		case "k8s-logs":
			return k8sLogs(ctx, p)
		default:
			return nil, fmt.Errorf("connectops-k8s %s(cli): kubectl argv 实现待落地轮", op)
		}
	case ChannelHTTP:
		return nil, ErrHTTPDeferred
	default:
		return nil, fmt.Errorf("未知通道 %q（仅支持 cli|http）", channel)
	}
}

// KubeconfigPathFromEnv kubeconfig 路径取值：仅经环境变量注入，零明文。
// 依次取 KUBECONFIG_PATH、KUBECONFIG，均未设置时回退 ~/.kube/config。
func KubeconfigPathFromEnv() string {
	if v := os.Getenv("KUBECONFIG_PATH"); v != "" {
		return v
	}
	if v := os.Getenv("KUBECONFIG"); v != "" {
		return v
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	return home + "/.kube/config"
}

// deploymentRef 拆出 deploy/<name>、deployment/<name> 前缀写法；返回 (名, 是否 deployment)。
func deploymentRef(name string) (string, bool) {
	for _, pre := range []string{"deploy/", "deployment/", "deployments/"} {
		if strings.HasPrefix(name, pre) && len(name) > len(pre) {
			return name[len(pre):], true
		}
	}
	return name, false
}

// resolveDeploymentPod 按 app=<name> label 取 deployment 的最新可用 pod：
// kubectl get pods -l app=<name>（argv，不经 shell），json 解析后取首个 phase=Running 的 pod。
func resolveDeploymentPod(ctx context.Context, kc, ns, name, contextArg string) (string, error) {
	args := []string{"--kubeconfig=" + kc, "--namespace=" + ns}
	if contextArg != "" {
		args = append(args, "--context="+contextArg)
	}
	args = append(args, "get", "pods", "-l", "app="+name, "-o", "json")
	var stdout, stderr bytes.Buffer
	cmd := exec.CommandContext(ctx, "kubectl", args...)
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		msg := strings.TrimSpace(stderr.String())
		if msg == "" {
			msg = err.Error()
		}
		return "", fmt.Errorf("k8s-logs: 解析 deployment %s pod 失败: %s", name, msg)
	}
	var pl PodList
	if err := json.Unmarshal(stdout.Bytes(), &pl); err != nil {
		return "", fmt.Errorf("k8s-logs: 解析 kubectl get pods 输出失败: %w", err)
	}
	for _, it := range pl.Items {
		if it.Status.Phase == "Running" {
			return it.Metadata.Name, nil
		}
	}
	if len(pl.Items) > 0 {
		return pl.Items[0].Metadata.Name, nil // 无 Running 时退回首个，仍给明确语义
	}
	return "", fmt.Errorf("k8s-logs: namespace=%s 下未找到 app=%s 的 pod", ns, name)
}

// PodList kubectl get pods -o json 所需最小字段。
type PodList struct {
	Items []struct {
		Metadata struct {
			Name string `json:"name"`
		} `json:"metadata"`
		Status struct {
			Phase string `json:"phase"`
		} `json:"status"`
	} `json:"items"`
}

// k8sLogs cli 通道落地：kubectl --kubeconfig=<env 注入路径> logs argv（不经 shell）。
// name 支持 pod 名、deploy/<name>、deployment/<name>，或 kind=deployment 时按 app=<name> 解析；
// stdout 原样返回；stderr/exit≠0 一律 error。
func k8sLogs(ctx context.Context, p Params) ([]byte, error) {
	kc := KubeconfigPathFromEnv()
	if kc == "" {
		return nil, fmt.Errorf("k8s-logs: kubeconfig 路径未注入（设 KUBECONFIG_PATH 或 KUBECONFIG）")
	}
	name := p.Name
	if name == "" {
		name = p.Resource
	}
	ns := p.Namespace
	if ns == "" {
		ns = "default"
	}
	// deployment/app-label 解析：deploy/<name> 前缀写法，或显式 kind=deployment。
	ref, isDeploy := deploymentRef(name)
	if !isDeploy && strings.EqualFold(p.Kind, "deployment") {
		isDeploy = true
	}
	if isDeploy {
		resolved, err := resolveDeploymentPod(ctx, kc, ns, ref, p.Context)
		if err != nil {
			return nil, err
		}
		name = resolved
	}
	args := []string{"--kubeconfig=" + kc, "--namespace=" + ns}
	if p.Context != "" {
		args = append(args, "--context="+p.Context)
	}
	args = append(args, "logs", name)
	if p.Container != "" {
		args = append(args, "-c", p.Container)
	}
	if p.Tail != "" {
		args = append(args, "--tail="+p.Tail)
	}
	if p.Since != "" {
		args = append(args, "--since="+p.Since)
	}
	var stdout, stderr bytes.Buffer
	cmd := exec.CommandContext(ctx, "kubectl", args...)
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		msg := strings.TrimSpace(stderr.String())
		if msg == "" {
			msg = err.Error()
		}
		return nil, fmt.Errorf("k8s-logs: kubectl 失败: %s", msg)
	}
	return stdout.Bytes(), nil
}

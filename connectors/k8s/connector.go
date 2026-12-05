// Package k8s —— connectops-k8s：k8s 集群工具调用域 OpsConnector。
// 定义与代码同仓（connector.md 规则 12）；cli 通道=kubectl argv（kubeconfig 经环境变量注入），
// http 通道 declared-deferred：显式报错，不静默降级（决策见 docs/connector.md）。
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
	Manifest  string `json:"manifest,omitempty"`  // k8s-apply：inline YAML/JSON 文本
	File      string `json:"file,omitempty"`      // k8s-apply：manifest 文件路径（manifest 为空时用）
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
	Output    string `json:"output,omitempty"` // k8s-get 输出格式：json（默认）|yaml|wide|name
	Action    string `json:"action,omitempty"` // k8s-rollout 子动作：status（默认）|undo|restart
}

// Validate 参数校验。
func (p Params) Validate(op string) error {
	switch op {
	case "k8s-apply":
		if p.Manifest == "" && p.File == "" {
			return fmt.Errorf("k8s-apply 需要 manifest（inline 文本）或 file（manifest 路径）")
		}
	case "k8s-get":
		if p.Resource == "" {
			return fmt.Errorf("k8s-get 需要 resource")
		}
	case "k8s-logs", "k8s-rollout":
		if p.Resource == "" && p.Name == "" {
			return fmt.Errorf("%s 需要 resource（或 name）", op)
		}
		if a := p.Action; a != "" && a != "status" && a != "undo" && a != "restart" {
			return fmt.Errorf("k8s-rollout: 非法 action %q（status|undo|restart）", a)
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

// ChannelFromEnv 通道选择：K8S_CHANNEL 决定，默认 cli（http declared-deferred）。
func ChannelFromEnv() string {
	if v := os.Getenv("K8S_CHANNEL"); v != "" {
		return v
	}
	return ChannelCLI
}

// InvokeConfig 显式配置执行（cli 通道=kubectl argv，不经 shell；http 通道显式报错）。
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
		case "k8s-apply":
			return k8sApply(ctx, p)
		case "k8s-get":
			return k8sGet(ctx, p)
		case "k8s-rollout":
			return k8sRollout(ctx, p)
		}
		return nil, fmt.Errorf("connectops-k8s %s(cli): 未实现", op)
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

// baseArgs 组装公共 kubectl 前缀：--kubeconfig（env 注入路径）+ namespace/context。
func baseArgs(kc, ns, contextArg string) []string {
	args := []string{"--kubeconfig=" + kc, "--namespace=" + ns}
	if contextArg != "" {
		args = append(args, "--context="+contextArg)
	}
	return args
}

// kubectlRun 执行一次 kubectl argv（不经 shell）；stdin 非空则喂入。
// stdout 原样返回；exit≠0 时以 stderr（回退 err.Error()）报错。
func kubectlRun(ctx context.Context, argv []string, stdin []byte) ([]byte, error) {
	var stdout, stderr bytes.Buffer
	cmd := exec.CommandContext(ctx, "kubectl", argv...)
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if len(stdin) > 0 {
		cmd.Stdin = bytes.NewReader(stdin)
	}
	if err := cmd.Run(); err != nil {
		msg := strings.TrimSpace(stderr.String())
		if msg == "" {
			msg = err.Error()
		}
		return nil, fmt.Errorf("kubectl 失败: %s", msg)
	}
	return stdout.Bytes(), nil
}

// k8sApply cli 通道：kubectl apply -f <file> 或 apply -f -（manifest inline 经 stdin）。
func k8sApply(ctx context.Context, p Params) ([]byte, error) {
	kc := KubeconfigPathFromEnv()
	if kc == "" {
		return nil, fmt.Errorf("k8s-apply: kubeconfig 路径未注入（设 KUBECONFIG_PATH 或 KUBECONFIG）")
	}
	ns := p.Namespace
	if ns == "" {
		ns = "default"
	}
	args := baseArgs(kc, ns, p.Context)
	var stdin []byte
	if p.File != "" {
		args = append(args, "apply", "-f", p.File)
	} else {
		args = append(args, "apply", "-f", "-")
		stdin = []byte(p.Manifest)
	}
	out, err := kubectlRun(ctx, args, stdin)
	if err != nil {
		return nil, fmt.Errorf("k8s-apply: %w", err)
	}
	return out, nil
}

// k8sGet cli 通道：kubectl get <resource> [-o <output>]（output 默认 json，机读友好）。
// resource 支持带名字写法（如 deploy/cored、pods/<name>），kubectl 原样透传。
func k8sGet(ctx context.Context, p Params) ([]byte, error) {
	kc := KubeconfigPathFromEnv()
	if kc == "" {
		return nil, fmt.Errorf("k8s-get: kubeconfig 路径未注入（设 KUBECONFIG_PATH 或 KUBECONFIG）")
	}
	ns := p.Namespace
	if ns == "" {
		ns = "default"
	}
	outFmt := p.Output
	if outFmt == "" {
		outFmt = "json"
	}
	switch outFmt {
	case "json", "yaml", "wide", "name", "jsonpath":
	default:
		return nil, fmt.Errorf("k8s-get: 非法 output %q（json|yaml|wide|name|jsonpath）", outFmt)
	}
	args := baseArgs(kc, ns, p.Context)
	args = append(args, "get", p.Resource, "-o", outFmt)
	out, err := kubectlRun(ctx, args, nil)
	if err != nil {
		return nil, fmt.Errorf("k8s-get: %w", err)
	}
	return out, nil
}

// k8sRollout cli 通道：kubectl rollout <action> <resource>。
// action：status（默认，等待滚动完成）/ undo（回滚上一版本）/ restart（重启工作负载）；
// image 参数留给调用方先经 k8s-apply 换版本——本 op 只做 rollout 语义动作。
func k8sRollout(ctx context.Context, p Params) ([]byte, error) {
	kc := KubeconfigPathFromEnv()
	if kc == "" {
		return nil, fmt.Errorf("k8s-rollout: kubeconfig 路径未注入（设 KUBECONFIG_PATH 或 KUBECONFIG）")
	}
	ns := p.Namespace
	if ns == "" {
		ns = "default"
	}
	target := p.Resource
	if target == "" {
		target = p.Name
	}
	action := p.Action
	if action == "" {
		action = "status"
	}
	args := baseArgs(kc, ns, p.Context)
	args = append(args, "rollout", action, target)
	out, err := kubectlRun(ctx, args, nil)
	if err != nil {
		return nil, fmt.Errorf("k8s-rollout: %w", err)
	}
	return out, nil
}

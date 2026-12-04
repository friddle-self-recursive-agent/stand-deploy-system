package k8s

// 真实集成测试：K8S_LOGS_INTEGRATION=1 时跑，走本机 kubeconfig（KUBECONFIG_PATH 注入），
// 取 namespace=service 的 cored deployment 日志，断言非空且含真实日志行。无该开关时 t.Skip。

import (
	"context"
	"os"
	"os/exec"
	"strings"
	"testing"
)

func integrationEnabled(t *testing.T) {
	t.Helper()
	if os.Getenv("K8S_LOGS_INTEGRATION") != "1" {
		t.Skip("跳过真实集成测试（设 K8S_LOGS_INTEGRATION=1 启用）")
	}
}

// resolveCoredPod 用 kubectl get pods -l app=cored -o jsonpath 找一个真实 pod 名。
func resolveCoredPod(t *testing.T, kc string) string {
	t.Helper()
	out, err := exec.Command("kubectl", "--kubeconfig="+kc, "--namespace=service",
		"get", "pods", "-l", "app=cored", "-o", "jsonpath={.items[0].metadata.name}").CombinedOutput()
	if err != nil {
		t.Fatalf("kubectl get pods 失败: %v\n%s", err, out)
	}
	name := strings.TrimSpace(string(out))
	if name == "" {
		t.Fatal("namespace=service 下没有 app=cored pod，集成测试前置不满足")
	}
	return name
}

func TestK8sLogsIntegration(t *testing.T) {
	integrationEnabled(t)
	kc := KubeconfigPathFromEnv()
	if kc == "" {
		t.Fatal("kubeconfig 路径未注入（设 KUBECONFIG_PATH=/home/friddle/.kube/config_inner）")
	}
	pod := resolveCoredPod(t, kc)

	out, err := InvokeConfig(context.Background(), ChannelCLI, "k8s-logs", Params{
		Name:      pod,
		Namespace: "service",
		Tail:      "50",
	})
	if err != nil {
		t.Fatalf("k8s-logs 失败: %v", err)
	}
	logs := strings.TrimSpace(string(out))
	if logs == "" {
		t.Fatalf("k8s-logs 返回空（pod=%s）", pod)
	}
	lines := strings.Split(logs, "\n")
	if len(lines) == 0 {
		t.Fatalf("k8s-logs 无日志行（pod=%s）", pod)
	}
	t.Logf("真实日志 pod=%s 行数=%d 前 5 行：", pod, len(lines))
	for i := 0; i < len(lines) && i < 5; i++ {
		t.Logf("  %s", lines[i])
	}
	// 断言包含 CORED_READY 或至少一条 cored 真实日志内容（非空行）。
	if strings.Contains(logs, "CORED_READY") {
		return
	}
	for _, l := range lines {
		if strings.TrimSpace(l) != "" {
			return // 真实日志行，满足断言
		}
	}
	t.Fatalf("日志无真实内容（pod=%s）", pod)
}

func TestK8sLogsFollowRejected(t *testing.T) {
	if _, err := InvokeConfig(context.Background(), ChannelCLI, "k8s-logs", Params{
		Name: "x", Follow: true,
	}); err == nil {
		t.Fatal("follow=true 应显式拒绝")
	}
}

// TestK8sLogsDeploymentIntegration 用 deployment 名（而非 pod 名）取日志：
// name=deploy/cored 触发 app-label 解析，断言解析出的 pod 日志非空。
func TestK8sLogsDeploymentIntegration(t *testing.T) {
	integrationEnabled(t)
	out, err := InvokeConfig(context.Background(), ChannelCLI, "k8s-logs", Params{
		Name:      "deploy/cored",
		Namespace: "service",
		Tail:      "50",
	})
	if err != nil {
		t.Fatalf("k8s-logs(deploy/cored) 失败: %v", err)
	}
	logs := strings.TrimSpace(string(out))
	if logs == "" {
		t.Fatal("k8s-logs(deploy/cored) 返回空")
	}
	lines := strings.Split(logs, "\n")
	t.Logf("deploy/cored 解析成功，日志行数=%d 前 5 行：", len(lines))
	for i := 0; i < len(lines) && i < 5; i++ {
		t.Logf("  %s", lines[i])
	}
}

// TestK8sLogsDeploymentKindParam 覆盖 kind=deployment 显式参数路径（name=cored 无前缀）。
func TestK8sLogsDeploymentKindParam(t *testing.T) {
	integrationEnabled(t)
	out, err := InvokeConfig(context.Background(), ChannelCLI, "k8s-logs", Params{
		Name:      "cored",
		Kind:      "deployment",
		Namespace: "service",
		Tail:      "20",
	})
	if err != nil {
		t.Fatalf("k8s-logs(kind=deployment) 失败: %v", err)
	}
	if strings.TrimSpace(string(out)) == "" {
		t.Fatal("k8s-logs(kind=deployment) 返回空")
	}
	t.Logf("kind=deployment name=cored 取到日志 %d 字节", len(out))
}

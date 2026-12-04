package docker

// 真实集成测试：K8S_LOGS_INTEGRATION=1 时跑，ssh root@203.0.113.12 -p 2222（本机 key 已授权）
// 取 docker logs onedev --tail 5，断言非空。无该开关时 t.Skip。

import (
	"context"
	"os"
	"strings"
	"testing"
)

func TestDockerLogsIntegration(t *testing.T) {
	if os.Getenv("K8S_LOGS_INTEGRATION") != "1" {
		t.Skip("跳过真实集成测试（设 K8S_LOGS_INTEGRATION=1 启用）")
	}
	out, err := InvokeConfig(context.Background(), ChannelCLI, "docker-logs", Params{
		Host:      "203.0.113.12",
		Port:      "2222",
		User:      "root",
		Container: "onedev",
		Tail:      "5",
	})
	if err != nil {
		t.Fatalf("docker-logs 失败: %v", err)
	}
	logs := strings.TrimSpace(string(out))
	if logs == "" {
		t.Fatal("docker-logs 返回空（onedev）")
	}
	lines := strings.Split(logs, "\n")
	t.Logf("真实 docker logs onedev 行数=%d 前 5 行：", len(lines))
	for i := 0; i < len(lines) && i < 5; i++ {
		t.Logf("  %s", lines[i])
	}
}

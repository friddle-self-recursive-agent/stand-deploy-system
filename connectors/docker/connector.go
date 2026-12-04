// Package docker —— connectops-docker：docker 主机工具调用域 OpsConnector 骨架。
// 本版 cli 通道=ssh root@host -p port docker ...（argv 拼装，不经 shell）；http 通道 declared-deferred。
// ssh key 一律 Provider secret 引用式取值（环境变量注入），实现侧零明文。
// 实测台账：中枢机 203.0.113.12:2222（hostname inner-service），dockerd 本机，OneDev 6610。
package docker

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
	Host      string `json:"host,omitempty"`      // ssh 目标主机（缺省经 DOCKER_SSH_HOST 注入）
	Port      string `json:"port,omitempty"`      // ssh 端口（缺省 22 / DOCKER_SSH_PORT）
	User      string `json:"user,omitempty"`      // ssh 用户（缺省 root / DOCKER_SSH_USER）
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
		switch op {
		case "docker-logs":
			return dockerLogs(ctx, p)
		default:
			return nil, fmt.Errorf("connectops-docker %s(cli): ssh+docker argv 实现待落地轮", op)
		}
	case ChannelHTTP:
		return nil, ErrHTTPDeferred
	default:
		return nil, fmt.Errorf("未知通道 %q（仅支持 cli|http）", channel)
	}
}

// sshTargetFrom 解析 ssh 目标 host/port/user：Params 优先，缺省经环境变量注入（零明文，key 走 agent/默认 key）。
func sshTargetFrom(p Params) (host, port, user string) {
	host = p.Host
	if host == "" {
		host = os.Getenv("DOCKER_SSH_HOST")
	}
	port = p.Port
	if port == "" {
		port = os.Getenv("DOCKER_SSH_PORT")
	}
	if port == "" {
		port = "22"
	}
	user = p.User
	if user == "" {
		user = os.Getenv("DOCKER_SSH_USER")
	}
	if user == "" {
		user = "root"
	}
	return host, port, user
}

// dockerLogs cli 通道落地：ssh -o BatchMode=yes -p <port> <user>@<host> docker logs [--tail N] <container>。
// argv 拼装不经 shell；stdout 原样返回；stderr/exit≠0 一律 error。
func dockerLogs(ctx context.Context, p Params) ([]byte, error) {
	host, port, user := sshTargetFrom(p)
	if host == "" {
		return nil, fmt.Errorf("docker-logs: host 未指定（Params.host 或环境变量 DOCKER_SSH_HOST）")
	}
	if _, err := strconv.Atoi(port); err != nil {
		return nil, fmt.Errorf("docker-logs: port 非法 %q", port)
	}
	sshArgs := []string{"-o", "BatchMode=yes", "-p", port, user + "@" + host, "docker", "logs"}
	if p.Tail != "" {
		if _, err := strconv.Atoi(p.Tail); err != nil {
			return nil, fmt.Errorf("docker-logs: tail 非法 %q（需整数）", p.Tail)
		}
		sshArgs = append(sshArgs, "--tail", p.Tail)
	}
	sshArgs = append(sshArgs, p.Container)
	var stdout, stderr bytes.Buffer
	cmd := exec.CommandContext(ctx, "ssh", sshArgs...)
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		msg := strings.TrimSpace(stderr.String())
		if msg == "" {
			msg = err.Error()
		}
		return nil, fmt.Errorf("docker-logs: ssh docker logs 失败: %s", msg)
	}
	// docker logs 会把容器 stderr 输出写远端 stderr（exit=0 仍属正常日志）：
	// stdout 非空原样返回；stdout 为空且 exit=0 时回退返回 stderr 内容。
	if stdout.Len() > 0 {
		return stdout.Bytes(), nil
	}
	return stderr.Bytes(), nil
}

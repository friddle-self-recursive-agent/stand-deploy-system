// Package docker —— connectops-docker：docker 主机工具调用域 OpsConnector。
// cli 通道=ssh root@host -p port docker ...（argv 拼装，不经本地 shell）；http 通道 declared-deferred
// （决策见 docs/connector.md：单次短命令无需常驻连接）。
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
	KeyFile   string `json:"keyFile,omitempty"`   // ssh 私钥路径（缺省 DOCKER_SSH_KEYFILE；部署侧注入，零明文）
	Container string `json:"container,omitempty"`
	Tail      string `json:"tail,omitempty"`
	Command   string `json:"command,omitempty"` // docker-exec 远端命令（容器内执行）
	All       bool   `json:"all,omitempty"`     // docker-ps 是否含停止容器（docker ps -a）
	Image     string `json:"image,omitempty"`
}

// Validate 参数校验。
func (p Params) Validate(op string) error {
	switch op {
	case "docker-logs", "docker-restart", "docker-exec":
		if p.Container == "" {
			return fmt.Errorf("%s 需要 container", op)
		}
		if op == "docker-exec" && p.Command == "" {
			return fmt.Errorf("docker-exec 需要 command")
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
		case "docker-ps":
			return dockerPs(ctx, p)
		case "docker-restart":
			return dockerRestart(ctx, p)
		case "docker-exec":
			return dockerExec(ctx, p)
		}
		return nil, fmt.Errorf("connectops-docker %s(cli): 未实现", op)
	case ChannelHTTP:
		return nil, ErrHTTPDeferred
	default:
		return nil, fmt.Errorf("未知通道 %q（仅支持 cli|http）", channel)
	}
}

// dockerLogs cli 通道：ssh -o BatchMode=yes -p <port> <user>@<host> docker logs [--tail N] <container>。
// argv 拼装不经本地 shell；stdout 原样返回；stderr/exit≠0 一律 error。
func dockerLogs(ctx context.Context, p Params) ([]byte, error) {
	host, port, user, keyFile := sshTargetFrom(p)
	if host == "" {
		return nil, fmt.Errorf("docker-logs: host 未指定（Params.host 或环境变量 DOCKER_SSH_HOST）")
	}
	if _, err := strconv.Atoi(port); err != nil {
		return nil, fmt.Errorf("docker-logs: port 非法 %q", port)
	}
	dockerArgs := []string{"docker", "logs"}
	if p.Tail != "" {
		if _, err := strconv.Atoi(p.Tail); err != nil {
			return nil, fmt.Errorf("docker-logs: tail 非法 %q（需整数）", p.Tail)
		}
		dockerArgs = append(dockerArgs, "--tail", p.Tail)
	}
	dockerArgs = append(dockerArgs, p.Container)
	stdout, stderr, err := runSSH(ctx, host, port, user, keyFile, dockerArgs)
	if err != nil {
		return nil, fmt.Errorf("docker-logs: ssh docker logs 失败: %s", err)
	}
	// docker logs 会把容器 stderr 输出写远端 stderr（exit=0 仍属正常日志）：
	// stdout 非空原样返回；stdout 为空且 exit=0 时回退返回 stderr 内容。
	if stdout.Len() > 0 {
		return stdout.Bytes(), nil
	}
	return stderr.Bytes(), nil
}

// sshTargetFrom 解析 ssh 目标 host/port/user/keyFile：Params 优先，缺省经环境变量注入
// （零明文，key 经 -i 显式路径或走 agent/默认 key）。
func sshTargetFrom(p Params) (host, port, user, keyFile string) {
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
	keyFile = p.KeyFile
	if keyFile == "" {
		keyFile = os.Getenv("DOCKER_SSH_KEYFILE")
	}
	return host, port, user, keyFile
}

// runSSH 组装 ssh argv（BatchMode + argv 拼装不经本地 shell）执行远端命令。
// 返回 stdout/stderr buffer；exit≠0 时 err 含远端 stderr。
func runSSH(ctx context.Context, host, port, user, keyFile string, remoteArgv []string) (*bytes.Buffer, *bytes.Buffer, error) {
	sshArgs := []string{"-o", "BatchMode=yes", "-o", "ConnectTimeout=15", "-p", port}
	if keyFile != "" {
		sshArgs = append(sshArgs, "-i", keyFile)
	}
	sshArgs = append(sshArgs, user+"@"+host)
	sshArgs = append(sshArgs, remoteArgv...)
	var stdout, stderr bytes.Buffer
	cmd := exec.CommandContext(ctx, "ssh", sshArgs...)
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		msg := strings.TrimSpace(stderr.String())
		if msg == "" {
			msg = err.Error()
		}
		return &stdout, &stderr, errors.New(msg)
	}
	return &stdout, &stderr, nil
}

// dockerPs cli 通道：docker ps [--all]，每容器一行 JSON（--format '{{json .}}'）。
// format 参数含空格，经 ssh 单串传递会被远端 shell 重切——argv 元素内嵌单引号保护。
func dockerPs(ctx context.Context, p Params) ([]byte, error) {
	host, port, user, keyFile := sshTargetFrom(p)
	if host == "" {
		return nil, fmt.Errorf("docker-ps: host 未指定（Params.host 或环境变量 DOCKER_SSH_HOST）")
	}
	argv := []string{"docker", "ps", "--format", `'{{json .}}'`, "--no-trunc"}
	if p.All {
		argv = append(argv, "--all")
	}
	stdout, _, err := runSSH(ctx, host, port, user, keyFile, argv)
	if err != nil {
		return nil, fmt.Errorf("docker-ps: ssh docker ps 失败: %s", err)
	}
	return stdout.Bytes(), nil
}

// dockerRestart cli 通道：docker restart <container>（幂等，可再执行一次恢复）。
func dockerRestart(ctx context.Context, p Params) ([]byte, error) {
	host, port, user, keyFile := sshTargetFrom(p)
	if host == "" {
		return nil, fmt.Errorf("docker-restart: host 未指定（Params.host 或环境变量 DOCKER_SSH_HOST）")
	}
	stdout, _, err := runSSH(ctx, host, port, user, keyFile, []string{"docker", "restart", p.Container})
	if err != nil {
		return nil, fmt.Errorf("docker-restart: ssh docker restart 失败: %s", err)
	}
	return stdout.Bytes(), nil
}

// dockerExec cli 通道：docker exec <container> sh -c '<command>'。
// 远端命令经 ssh 单串传递（ssh 自身会把参数用空格拼给远端 shell），这里显式 sh -c + 单引号
// 转义，保证 command 整体作为容器内 shell 脚本执行。
func dockerExec(ctx context.Context, p Params) ([]byte, error) {
	host, port, user, keyFile := sshTargetFrom(p)
	if host == "" {
		return nil, fmt.Errorf("docker-exec: host 未指定（Params.host 或环境变量 DOCKER_SSH_HOST）")
	}
	quoted := "'" + strings.ReplaceAll(p.Command, "'", `'\''`) + "'"
	argv := []string{"docker", "exec", p.Container, "sh", "-c", quoted}
	stdout, stderr, err := runSSH(ctx, host, port, user, keyFile, argv)
	if err != nil {
		return nil, fmt.Errorf("docker-exec: ssh docker exec 失败: %s", err)
	}
	if stdout.Len() > 0 {
		return stdout.Bytes(), nil
	}
	return stderr.Bytes(), nil
}

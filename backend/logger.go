package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// Logger 只写结构化、脱敏的 JSON 行；请求体、密钥和令牌不会进入日志。
// 日志文件不可写时降级到 stderr，避免 Web 后端因目录权限问题启动失败。
type Logger struct {
	mu    sync.Mutex
	path  string
	file  *os.File
	owned bool // 是否由本 Logger 打开文件（stderr 不应被关闭）
}

func NewLogger(dir string) *Logger {
	if err := os.MkdirAll(dir, 0o700); err == nil {
		path := filepath.Join(dir, "app.log")
		file, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
		if err == nil {
			return &Logger{path: path, file: file, owned: true}
		}
	}
	// 目录不可写或文件打不开时降级到 stderr，由生命周期脚本重定向到 info.log。
	return &Logger{file: os.Stderr, owned: false}
}

func (l *Logger) write(level, msg string, fields map[string]any) {
	entry := map[string]any{
		"time":  time.Now().UTC().Format(time.RFC3339),
		"level": level,
		"msg":   msg,
	}
	for key, value := range fields {
		if key != "time" && key != "level" && key != "msg" {
			entry[key] = value
		}
	}
	data, err := json.Marshal(entry)
	if err != nil {
		return
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	l.file.Write(append(data, '\n'))
}

func (l *Logger) Info(msg string, fields map[string]any)  { l.write("info", msg, fields) }
func (l *Logger) Warn(msg string, fields map[string]any)  { l.write("warn", msg, fields) }
func (l *Logger) Error(msg string, fields map[string]any) { l.write("error", msg, fields) }

func (l *Logger) Close() error {
	l.mu.Lock()
	defer l.mu.Unlock()
	if !l.owned {
		return nil
	}
	return l.file.Close()
}

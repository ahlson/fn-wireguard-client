package main

import (
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"sync"
)

// Logger 只写结构化、脱敏的 JSON 行；请求体、密钥和令牌不会进入日志。
// 日志文件不可写时降级到 stderr，绝不因此中断服务。
type Logger struct {
	mu     sync.Mutex
	path   string
	file   *os.File
	writer io.Writer
}

func NewLogger(dir string) *Logger {
	l := &Logger{writer: os.Stderr}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return l
	}
	path := filepath.Join(dir, "app.log")
	file, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return l
	}
	l.path = path
	l.file = file
	l.writer = file
	return l
}

func (l *Logger) Log(level, msg string, fields map[string]any) {
	l.mu.Lock()
	defer l.mu.Unlock()
	entry := map[string]any{"time": nowRFC3339(), "level": level, "msg": msg}
	for k, v := range fields {
		if k == "private_key" || k == "preshared_key" || k == "token" || k == "csrf_token" {
			continue
		}
		entry[k] = v
	}
	data, _ := json.Marshal(entry)
	_, _ = l.writer.Write(append(data, '\n'))
}

func (l *Logger) Close() error {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.file != nil {
		return l.file.Close()
	}
	return nil
}

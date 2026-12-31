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
const maxLogBytes = 5 << 20 // 5 MiB，超过轮转保留 1 份（app.log.1）

type Logger struct {
	mu    sync.Mutex
	path  string
	file  *os.File
	size  int64
	owned bool // 是否由本 Logger 打开文件（stderr 不应被关闭）
}

func NewLogger(dir string) *Logger {
	if err := os.MkdirAll(dir, 0o700); err == nil {
		path := filepath.Join(dir, "app.log")
		file, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
		if err == nil {
			var size int64
			if info, err := file.Stat(); err == nil {
				size = info.Size()
			}
			return &Logger{path: path, file: file, size: size, owned: true}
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
	if l.owned && l.size > maxLogBytes {
		l.rotateLocked()
	}
	n, _ := l.file.Write(append(data, '\n'))
	l.size += int64(n)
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

// rotateLocked 把 app.log 轮转为 app.log.1（覆盖旧份），再开新文件。调用方须持锁。
func (l *Logger) rotateLocked() {
	l.file.Close()
	_ = os.Rename(l.path, l.path+".1")
	file, err := os.OpenFile(l.path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		l.file = os.Stderr
		l.owned = false
		l.size = 0
		return
	}
	l.file = file
	l.size = 0
}

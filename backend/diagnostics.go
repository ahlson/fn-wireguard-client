package main

import (
	"os"
	"os/exec"
	"runtime"
	"strconv"
	"strings"
)

// Diagnostic 是只读环境检查结果。这里不会执行任何来自请求的命令。
type Diagnostic struct {
	Name   string `json:"name"`
	Status string `json:"status"`
	Detail string `json:"detail"`
}

func runDiagnostics(dataDir string, helper *helperClient) []Diagnostic {
	networkDiag := Diagnostic{Name: "网络控制", Status: "unavailable", Detail: "root Helper 不可用，请确认 Helper 已启动"}
	if helper != nil && helper.available() {
		if status, err := helper.status(); err == nil {
			moduleText := "内核模块未知"
			if status.KernelModule {
				moduleText = "WireGuard 内核模块已加载"
			}
			networkDiag = Diagnostic{Name: "网络控制", Status: "ok", Detail: "root Helper 就绪（wgctrl/netlink） · " + moduleText}
		} else {
			networkDiag = Diagnostic{Name: "网络控制", Status: "error", Detail: "Helper 连接失败：" + err.Error()}
		}
	}
	out := []Diagnostic{
		{Name: "运行时", Status: "ok", Detail: runtime.GOOS + "/" + runtime.GOARCH + " " + runtime.Version()},
		networkDiag,
	}
	out = append(out, diagnosticKernel())
	out = append(out, diagnosticModule("wireguard"))
	out = append(out, diagnosticTool("ip"))
	// wg 命令非必需：Helper 通过 wgctrl(netlink) 直接操作内核，不依赖用户态 wg。
	out = append(out, Diagnostic{
		Name: "工具 wg", Status: "info",
		Detail: "非必需：Helper 使用 wgctrl/netlink，不调用用户态 wg 命令",
	})
	out = append(out, diagnosticTUN())
	out = append(out, diagnosticDataDir(dataDir))
	out = append(out, Diagnostic{
		Name:   "运行用户",
		Status: "info",
		Detail: "uid=" + strconv.Itoa(os.Geteuid()) + "，TRIM_USERNAME=" + envOr("TRIM_USERNAME", "未设置"),
	})
	return out
}

func diagnosticKernel() Diagnostic {
	data, err := os.ReadFile("/proc/sys/kernel/osrelease")
	if err != nil {
		return Diagnostic{Name: "内核版本", Status: "unknown", Detail: "非 Linux 或无法读取 /proc/sys/kernel/osrelease"}
	}
	return Diagnostic{Name: "内核版本", Status: "ok", Detail: strings.TrimSpace(string(data))}
}

func diagnosticModule(name string) Diagnostic {
	data, err := os.ReadFile("/proc/modules")
	if err != nil {
		return Diagnostic{Name: "内核模块 " + name, Status: "unknown", Detail: "无法读取 /proc/modules"}
	}
	for _, line := range strings.Split(string(data), "\n") {
		if strings.HasPrefix(line, name+" ") {
			return Diagnostic{Name: "内核模块 " + name, Status: "ok", Detail: "已在 /proc/modules 中找到"}
		}
	}
	return Diagnostic{Name: "内核模块 " + name, Status: "missing", Detail: "未在 /proc/modules 中找到，需在真机确认"}
}

func diagnosticTool(name string) Diagnostic {
	path, err := exec.LookPath(name)
	if err != nil {
		return Diagnostic{Name: "工具 " + name, Status: "missing", Detail: "未找到可执行文件"}
	}
	return Diagnostic{Name: "工具 " + name, Status: "ok", Detail: path}
}

func diagnosticTUN() Diagnostic {
	info, err := os.Stat("/dev/net/tun")
	if err != nil {
		return Diagnostic{Name: "TUN 设备", Status: "unknown", Detail: "无法读取 /dev/net/tun"}
	}
	return Diagnostic{Name: "TUN 设备", Status: "ok", Detail: "设备存在，mode=" + info.Mode().String()}
}

func diagnosticDataDir(dir string) Diagnostic {
	info, err := os.Stat(dir)
	if err != nil {
		return Diagnostic{Name: "数据目录", Status: "error", Detail: "无法访问数据目录"}
	}
	return Diagnostic{Name: "数据目录", Status: "ok", Detail: dir + " mode=" + info.Mode().Perm().String()}
}

func envOr(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}

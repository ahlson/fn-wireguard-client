package main

// 临时验证工具：创建一个 WireGuard 对端接口 wg-peer 用于握手测试。
// 仅用于真机验证，不进入交付 FPK。
import (
	"fmt"
	"net"
	"os"
	"time"

	"github.com/vishvananda/netlink"
	"golang.zx2c4.com/wireguard/wgctrl"
	"golang.zx2c4.com/wireguard/wgctrl/wgtypes"
)

func main() {
	if len(os.Args) < 2 {
		fmt.Fprintln(os.Stderr, "usage: peertest <wg-fn-public-key>")
		os.Exit(1)
	}
	clientPub, err := wgtypes.ParseKey(os.Args[1])
	if err != nil {
		panic(err)
	}
	serverKey, err := wgtypes.GeneratePrivateKey()
	if err != nil {
		panic(err)
	}

	// 清理可能存在的旧对端接口。
	if old, err := netlink.LinkByName("wg-peer"); err == nil {
		_ = netlink.LinkDel(old)
	}
	link := &netlink.GenericLink{LinkAttrs: netlink.LinkAttrs{Name: "wg-peer"}, LinkType: "wireguard"}
	if err := netlink.LinkAdd(link); err != nil {
		panic(err)
	}
	cur, err := netlink.LinkByName("wg-peer")
	if err != nil {
		panic(err)
	}
	addr, _ := netlink.ParseAddr("10.99.1.1/32")
	_ = netlink.AddrAdd(cur, addr)
	_ = netlink.LinkSetMTU(cur, 1420)

	wc, err := wgctrl.New()
	if err != nil {
		panic(err)
	}
	defer wc.Close()
	_, ipnet, _ := net.ParseCIDR("10.99.0.2/32")
	port := 51820
	cfg := wgtypes.Config{
		PrivateKey: &serverKey,
		ListenPort: &port,
		Peers: []wgtypes.PeerConfig{{
			PublicKey:  clientPub,
			AllowedIPs: []net.IPNet{*ipnet},
		}},
	}
	if err := wc.ConfigureDevice("wg-peer", cfg); err != nil {
		panic(err)
	}
	if err := netlink.LinkSetUp(cur); err != nil {
		panic(err)
	}
	time.Sleep(200 * time.Millisecond)
	fmt.Println(serverKey.PublicKey().String())
}

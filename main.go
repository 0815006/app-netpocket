// NetPocket —— 绿色免安装桌面端网络抓包分析工具（Wails v3 入口）
package main

import (
	"embed"
	"log"

	"github.com/wailsapp/wails/v3/pkg/application"

	"netpocket/internal/proxyengine"
	"netpocket/internal/storage"
)

// frontend/dist 由 Vite 构建产出，Wails 内嵌分发。
//
//go:embed all:frontend/dist
var assets embed.FS

func main() {
	// 存储层：绿色目录探测 + 必要时降级到用户目录（降级结果通过 toast 事件告知前端）
	root, degraded, err := storage.ResolveRootDir()
	if err != nil {
		log.Fatalf("初始化会话存储根目录失败: %v", err)
	}

	proxyEngine := proxyengine.NewEngine()

	app := application.New(application.Options{
		Name:        "NetPocket",
		Description: "绿色免安装桌面端 HTTP/HTTPS 代理与底层网卡抓包分析工作台",
		Services: []application.Service{
			application.NewService(NewApp(root, degraded, proxyEngine)),
		},
		Assets: application.AssetOptions{
			Handler: application.AssetFileServerFS(assets),
		},
	})

	err = app.Run()
	if err != nil {
		log.Fatal(err)
	}
}

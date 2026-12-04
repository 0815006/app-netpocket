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

// appIcon 应用图标（窗口标题栏 / 任务栏 / Alt-Tab）。
// Windows 侧经 application.Options.Icon → CreateLargeHIconFromImage 转 HICON。
//
//go:embed build/appicon.png
var appIcon []byte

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
		Icon:        appIcon,
		Services: []application.Service{
			application.NewService(NewApp(root, degraded, proxyEngine)),
		},
		Assets: application.AssetOptions{
			Handler: application.AssetFileServerFS(assets),
		},
	})

	// Wails v3 不会自动创建主窗口：必须显式创建 Webview 窗口后再 Run，
	// 否则事件循环空跑、进程常驻但无窗口。
	app.NewWebviewWindowWithOptions(application.WebviewWindowOptions{
		Title:     "NetPocket —— 网络抓包分析工作台",
		Width:     1280,
		Height:    800,
		MinWidth:  1024,
		MinHeight: 680,
		// 深色底色，避免前端样式加载前的白闪（工具风高密度界面默认深色）
		BackgroundType:    application.BackgroundTypeSolid,
		BackgroundColour:  application.NewRGB(18, 18, 20),
		InitialPosition:   application.WindowCentered,
		EnableDragAndDrop: false,
	})

	err = app.Run()
	if err != nil {
		log.Fatal(err)
	}
}

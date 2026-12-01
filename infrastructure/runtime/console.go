package runtime

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/haihhhhh/ht_server_frame/app"
	"github.com/haihhhhh/ht_server_game_template/common/gamedata"
	"github.com/haihhhhh/ht_server_game_template/infrastructure/logging"
)

// 管理示例只读取本机标准输入；操作系统账号承担访问控制，不开放远程管理端口。
func console(application *app.App, resources *Resources) error {
	stop, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	logger := resources.Logger.With("component", "console")
	lines := make(chan string)
	go func() {
		defer close(lines)
		defer func() {
			if recover() != nil {
				logging.Panic("console")
				cancel()
			}
		}()
		scanner := bufio.NewScanner(os.Stdin)
		scanner.Buffer(make([]byte, 1024), 4096)
		for scanner.Scan() {
			select {
			case lines <- scanner.Text():
			case <-stop.Done():
				return
			}
		}
	}()
	logger.Info("命令：status | clock [offset <时长> | set <RFC3339时间> | reset] | reload-tables <完整配置包目录> | stop；正常停服使用 stop")
	for {
		select {
		case <-application.Done():
			return stopServer(application, resources)
		case <-stop.Done():
			return stopServer(application, resources)
		case line, ok := <-lines:
			if !ok {
				lines = nil
				continue
			}
			command, arg, _ := strings.Cut(strings.TrimSpace(line), " ")
			switch command {
			case "clock":
				if err := clockCommand(resources.Clock, arg); err != nil {
					logger.Warn("时钟命令执行失败", "error", err)
				}
			case "status":
				// 主动查询的结果直接回到终端，日志等级调高时仍能查看。
				fmt.Printf("%+v\n", application.Status())
			case "stop":
				return stopServer(application, resources)
			case "reload-tables":
				if resources.Data == nil {
					logger.Warn("当前服务未加载配置表")
					continue
				}
				manifest, err := gamedata.Manifest(strings.TrimSpace(arg))
				if err == nil {
					ctx, finish := context.WithTimeout(context.Background(), 10*time.Second)
					err = resources.Data.Reload(ctx, os.DirFS(strings.TrimSpace(arg)), manifest)
					finish()
				}
				if err != nil {
					logger.Error("重载失败，保留原配置；检查路径、清单和内容")
				} else {
					logger.Info("重载完成；业务运行对象由项目决定是否更新")
				}
			default:
				logger.Warn("未知命令")
			}
		}
	}
}
func stopServer(application *app.App, resources *Resources) error {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	var drainErr error
	if resources.BeforeStop != nil {
		drainErr = resources.BeforeStop(ctx)
	}
	return errors.Join(drainErr, application.Stop(ctx))
}

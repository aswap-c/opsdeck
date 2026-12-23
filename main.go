package main

import (
	"context"
	"errors"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"
	_ "time/tzdata"

	"opsplatform/internal/api"
	"opsplatform/internal/config"
	"opsplatform/internal/database"
	"opsplatform/internal/service"
)

func main() {
	cfg := config.Load()

	db, err := database.Init(cfg)
	if err != nil {
		log.Fatalf("初始化数据库失败: %v", err)
	}
	if n, err := service.CloseStaleTerminalSessions(db); err != nil {
		log.Printf("清理残留的进行中操作记录失败: %v", err)
	} else if n > 0 {
		log.Printf("已将 %d 条残留的进行中操作记录标记为已结束", n)
	}

	execSvc := service.NewExecService(db, cfg.SecretKey)
	deploySvc := service.NewDeployService(db, cfg.SecretKey)
	sched := service.NewScheduler(db, execSvc)
	if err := sched.Start(); err != nil {
		log.Fatalf("启动定时任务失败: %v", err)
	}

	monitorCtx, monitorCancel := context.WithCancel(context.Background())
	defer monitorCancel()
	go service.NewMonitor(db, cfg.SecretKey).Run(monitorCtx)
	go service.NewRecordCleaner(db).Run(monitorCtx)

	router := api.NewRouter(cfg, db, execSvc, deploySvc, sched)
	srv := &http.Server{
		Addr:              cfg.Addr,
		Handler:           router,
		ReadHeaderTimeout: 10 * time.Second,
	}

	go func() {
		displayAddr := cfg.Addr
		if len(displayAddr) > 0 && displayAddr[0] == ':' {
			displayAddr = "localhost" + displayAddr
		}
		log.Printf("OpsDeck 运维平台已启动: http://%s", displayAddr)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatalf("服务启动失败: %v", err)
		}
	}()

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit
	log.Println("正在关闭服务...")

	monitorCancel()
	shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer shutdownCancel()
	_ = srv.Shutdown(shutdownCtx)
	sched.Stop()
	// 进程退出时仍处于进行中的 Web 终端会话会被终止，同步结束对应的操作记录。
	if n, err := service.CloseStaleTerminalSessions(db); err != nil {
		log.Printf("结束进行中的操作记录失败: %v", err)
	} else if n > 0 {
		log.Printf("已结束 %d 条进行中的操作记录", n)
	}
	log.Println("服务已停止")
}

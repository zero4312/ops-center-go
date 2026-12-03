package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"opscenter/internal/server"
)

func main() {
	baseDir, err := os.Getwd()
	if err != nil {
		log.Fatal(err)
	}
	cfg, err := server.LoadConfig(baseDir)
	if err != nil {
		log.Fatal(err)
	}
	if err := os.MkdirAll(cfg.DataDir, 0700); err != nil {
		log.Fatal(err)
	}

	db, err := server.OpenDB(cfg)
	if err != nil {
		log.Fatal(err)
	}
	defer db.Close()

	crypt, err := server.OpenCryptor(cfg)
	if err != nil {
		log.Fatal(err)
	}

	s := server.NewServer(cfg, db, crypt)
	if err := s.EnsureAdmin(); err != nil {
		log.Printf("[startup] 初始化管理员失败: %v", err)
	}
	s.InitScheduler()
	defer s.StopScheduler()

	router := s.SetupRouter()
	httpServer := &http.Server{
		Addr:              fmt.Sprintf("%s:%d", cfg.Host, cfg.Port),
		Handler:           router,
		ReadHeaderTimeout: 15 * time.Second,
	}
	go func() {
		log.Printf("ops-center 已就绪：http://127.0.0.1:%d", cfg.Port)
		if err := httpServer.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatalf("HTTP 服务启动失败: %v", err)
		}
	}()

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_ = httpServer.Shutdown(ctx)
	log.Println("ops-center 已停止")
}

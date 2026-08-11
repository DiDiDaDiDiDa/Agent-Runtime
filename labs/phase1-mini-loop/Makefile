.PHONY: help test progress build run vet fmt clean

help:
	@echo "Phase 1 Lab —— 可用命令"
	@echo ""
	@echo "  make progress   逐个测试运行，显示整体完成进度（推荐日常用）"
	@echo "  make test       常规 go test（遇 TODO panic 会中止，看单点用）"
	@echo "  make test-race  带竞态检测"
	@echo "  make build      编译"
	@echo "  make vet        静态检查"
	@echo "  make run        跑 mock demo（零成本）"
	@echo ""
	@echo "实现顺序：transition → errors → retry → detector → executor → loop → recovery"

progress:
	@./progress.sh

test:
	@go test ./...

test-race:
	@go test -race ./...

build:
	@go build ./...

vet:
	@go vet ./...

fmt:
	@gofmt -l -w .

run:
	@go run . -goal "计算 (23*17+5)/2 并回显结果"

clean:
	@rm -rf ./data
	@go clean -testcache

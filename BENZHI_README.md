# BENZHI_README

这是一个 Go 后端应用，主要用途为：Youth Football Pathway is a production-style Go backend for coordinating youth football development across training centers， It keeps education reviews, training, competition participation, discipline decisions, and operational audit evidence in one transactional system。

## 项目说明

- 项目：11DingKing/youth-football-pathway
- 项目用途：Youth Football Pathway is a production-style Go backend for coordinating youth football development across training centers. It keeps education reviews, training, competition participation, discipline decisions, and operational audit evidence in one transactional system.
- Go 工具链：`golang:1.25.0`
- 前端工具链：无

## 标准构建、运行和测试命令

进入容器后执行：

```bash
# 编译
cd '/app' && GOTOOLCHAIN=local go build ./...

# 启动
cd '/app' && GOTOOLCHAIN=local go run ./cmd/server

# 测试
cd '/app' && GOTOOLCHAIN=local go test ./...
```

## Docker 构建和进入容器

```bash
chmod +x build_benzhi_docker.sh
./build_benzhi_docker.sh benzhi-task-13-amd64 linux/amd64
./build_benzhi_docker.sh benzhi-task-13-arm64 linux/arm64
docker run -it benzhi-task-13-amd64:latest
docker run -it --platform linux/arm64 benzhi-task-13-arm64:latest
```

## 题目验证命令

1. 预期退出码 0：`go test ./internal/storage/sqlite -run '^TestAthleteRegistrationFailureLeavesNoIdentityOrEducationRows$' -count=1`
2. 预期退出码 0：`go test ./...`
3. 预期退出码 0：`GOTOOLCHAIN=local go build -buildvcs=false ./... && GOTOOLCHAIN=local go vet ./...`

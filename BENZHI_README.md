# 项目一句话：做什么用的

## 构建 / 运行 / 测试

```text
go build ./...     # 编译
go run . run -cap 3 -ops "put:a:1,get:a,put:b:2"   # 启动
go test ./...      # 测试（如有）
```

## 评测镜像

本目录评测专用文件（勿覆盖项目自带 Dockerfile/README）：

- `benzhi.Dockerfile`
- `build_benzhi_docker.sh`
- `BENZHI_README.md`（本文件）

两种架构都要构建并进容器验证：

```bash
chmod +x build_benzhi_docker.sh
./build_benzhi_docker.sh <image-name> linux/arm64
./build_benzhi_docker.sh <image-name> linux/amd64
docker run -it <image-name>:latest
```

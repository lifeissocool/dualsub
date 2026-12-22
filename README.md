# dualsub

面向 NAS 的双语字幕工具。扫描字幕轨、提取字幕并合并为双语 SRT。扫描和提取统一使用 `ffmpeg` / `ffprobe`。

本目录是独立项目，和仓库外层的 Node 版 `dual-subtitle` 分开维护。

## 能力

- 网页操作：浏览目录、选择文件或整个目录、手动改字幕轨、查看进度
- 支持 `.mkv` `.webm` `.mp4` `.m4v` `.mov`
- 自动选择简体中文 + 英语文本轨，优先 SRT，避开 ASS 默认轨
- 若视频里已经有对应语言的双语字幕，会标记并跳过，不再生成新文件
- ASS / SSA / WebVTT 由 ffmpeg 转为 SRT 后再合并
- 待处理列表可勾选，只处理勾选的文件
- 已生成的 `*.chs-eng.srt` 可跳过
- 处理过程可取消；单个文件失败不影响后续文件
- 图形字幕（PGS、VobSub 等）无法转成 SRT

直接运行二进制时，系统需要已安装 `ffmpeg` 和 `ffprobe`。容器镜像已包含这两个工具。

## 网页怎么用

1. 打开页面后进入视频目录，可勾选若干文件；不勾选则扫描当前目录。
2. 需要子目录时勾选「包含子目录」，再点「扫描字幕轨」。
3. 扫描过程中按钮会显示进度。单个文件读轨失败或超时，会在列表里标出错误，其余文件继续扫描。
4. 在待处理列表中确认主/副字幕轨，勾选要处理的文件后开始。
5. 输出文件写在视频旁边，例如 `movie.chs-eng.srt`。

切换目录、重新选择文件或更改语言后，待处理列表会清空，需要重新扫描。

## 容器方式启动（推荐）

在 NAS 上进入本目录后执行：

```bash
chmod +x scripts/dualsub.sh
VIDEOS_DIR=/volume1/videos ./scripts/dualsub.sh start
```

脚本会构建镜像，并以 `restart: unless-stopped` 在后台运行。默认把宿主机 `/videos` 挂到容器内 `/videos`，端口 `8787`。请把 `VIDEOS_DIR` 改成 NAS 上的实际视频目录。

```bash
./scripts/dualsub.sh status
./scripts/dualsub.sh logs
./scripts/dualsub.sh stop
```

也可以直接用 Compose：

```bash
VIDEOS_DIR=/volume1/videos docker compose up -d --build
```

浏览器打开 `http://NAS地址:8787`。

### 查看日志

```bash
./scripts/dualsub.sh logs
# 或
docker logs -f --tail=200 dualsub
```

### 本机构建镜像后拷到 NAS

本地和 NAS 架构一致时（常见为 `linux/arm64`），可以先在电脑上构建，再导入 NAS，不必在 NAS 上编译：

```bash
# 电脑上，在 native 目录
docker build -t dualsub:latest .
docker save dualsub:latest -o dualsub-latest.tar

# 把 tar 拷到 NAS 后
docker load -i dualsub-latest.tar
VIDEOS_DIR=/volume1/videos docker compose up -d
```

如果 NAS 上已经有旧容器，先停掉再启动，确保用的是新镜像。

## 直接运行二进制

```bash
# 本机交叉编译
GOOS=linux GOARCH=arm64 go build -o dist/dualsub-linux-arm64 .

# NAS 上启动网页
./dualsub-linux-arm64 serve -addr :8787 -root /volume1/videos
```

命令行：

```bash
./dualsub scan /videos/电影/某部影片
./dualsub run -r -skip /videos/电视剧/某剧
./dualsub run -primary chs -secondary eng -skip=false movie.mkv
```

## 环境变量

| 变量 | 默认值 | 说明 |
|---|---|---|
| `DUALSUB_ADDR` | `:8787` | 网页监听地址 |
| `DUALSUB_ROOT` | `/videos` | 允许浏览的根目录，多个目录用逗号分隔 |
| `VIDEOS_DIR` | `/videos` | Compose / 启动脚本挂载的宿主机视频目录 |
| `DUALSUB_PORT` | `8787` | 映射到宿主机的端口 |
| `TZ` | `Asia/Shanghai` | 容器时区 |

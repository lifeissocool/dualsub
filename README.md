# dualsub

面向 NAS 的双语字幕工具。扫描字幕轨、提取字幕并合并为双语字幕。

## 工作方式

- **扫描**：统一使用 `ffprobe` 读取字幕轨，带超时，单个文件失败不影响其他文件。
- **提取（MKV / WebM）**：优先用内置稀疏解析，只读取块头和目标字幕，跳过音视频数据，不用把整部影片读完；解析失败时自动回退 `ffmpeg`。
- **提取（MP4 / M4V / MOV）**：使用 `ffmpeg`。
- 稀疏解析在 Linux 上会关闭顺序预读，进度按时间节流，减少 NAS 上的无效 I/O 和 CPU 占用。

## 能力

- 网页操作：浏览目录、选择文件或整个目录、手动改字幕轨、查看进度
- 支持 `.mkv` `.webm` `.mp4` `.m4v` `.mov`
- 自动选择简体中文 + 英语文本轨，优先 SRT，避开 ASS 默认轨
- 若视频里已经有对应语言的双语字幕，会标记并跳过，不再生成新文件
- ASS / SSA / WebVTT 会转成纯文本后再合并
- 合成字幕样式可在网页上设置（见下文）
- 待处理列表可勾选，只处理勾选的文件
- 已生成的 `*.chs-eng.srt` / `*.chs-eng.ass` 可跳过
- 处理过程可取消；单个文件失败不影响后续文件
- 图形字幕（PGS、VobSub 等）无法转成文本字幕

直接运行二进制时，系统需要已安装 `ffmpeg` 和 `ffprobe`。容器镜像已包含这两个工具。

## 合成字幕样式

网页顶部的「合成字幕样式」可设置：

| 选项 | 说明 |
|---|---|
| 输出格式 | `SRT`（兼容性好）或 `ASS`（样式更稳定） |
| 排列顺序 | 主字幕在上，或副字幕在上 |
| 字号 | 12–72，主要对 `ASS` 生效 |
| 颜色 | 主、副字幕分别设置；SRT 使用 `<font color>`，ASS 使用样式标签 |
| 加粗 | 主、副字幕可分别加粗 |
| 描边 | 仅 `ASS` 生效 |

页面里有实时预览，设置保存在本机浏览器。部分播放器会忽略 SRT 里的颜色标签，需要稳定效果时建议选 `ASS`。命令行目前使用默认样式（SRT、主字幕在上、无颜色）。

## 网页怎么用

1. 打开页面后进入视频目录，可勾选若干文件；不勾选则扫描当前目录。
2. 需要子目录时勾选「包含子目录」，再点「扫描字幕轨」。
3. 扫描过程中按钮会显示进度。单个文件读轨失败或超时，会在列表里标出错误，其余文件继续扫描。
4. 在待处理列表中确认主/副字幕轨，勾选要处理的文件。
5. 按需要调整「合成字幕样式」，再点「开始处理」。
6. 输出文件写在视频旁边，例如 `movie.chs-eng.srt` 或 `movie.chs-eng.ass`。

切换目录、重新选择文件、更改语言或输出格式后，待处理列表会清空，需要重新扫描。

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
# 电脑上，在项目目录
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

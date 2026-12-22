# dualsub

面向 NAS 的双语字幕工具。新实现放在本目录，使用 Go 编写，MKV 不再依赖旧版 ffmpeg。

## 能力

- 网页操作：浏览目录、选择文件或整个目录、手动改字幕轨、查看进度
- 自动选择简体中文 + 英语文本轨，优先 SRT，避开 ASS 默认轨和已内封的双语轨
- ASS / SSA / WebVTT 转为 SRT 后再合并
- MKV 一次扫描同时提取多条字幕，并跳过非目标轨的数据块
- 已生成的 `*.chs-eng.srt` 可跳过
- 单文件失败不影响后续文件

MP4 等非 MKV 格式仍需要系统安装 `ffmpeg` / `ffprobe`。

## 容器方式启动（推荐）

在 NAS 上进入本目录后执行：

```bash
chmod +x scripts/dualsub.sh
VIDEOS_DIR=/videos ./scripts/dualsub.sh start
```

脚本会构建镜像，并以 `restart: unless-stopped` 在后台运行。默认把宿主机 `/videos` 挂到容器内 `/videos`，端口 `8787`。

```bash
./scripts/dualsub.sh status
./scripts/dualsub.sh logs
./scripts/dualsub.sh stop
```

也可以直接用 Compose：

```bash
VIDEOS_DIR=/videos docker compose up -d --build
```

浏览器打开 `http://NAS地址:8787`。

## 直接运行二进制

```bash
# 本机交叉编译
cd native
GOOS=linux GOARCH=arm64 go build -o dist/dualsub-linux-arm64 .

# NAS 上启动网页
./dualsub-linux-arm64 serve -addr :8787 -root /videos
```


命令行：

```bash
./dualsub scan /videos/电影/某部影片
./dualsub run -r -skip /videos/电视剧/某剧
```

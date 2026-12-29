# dualsub

面向 NAS 的双语字幕工具。扫描字幕轨、提取字幕并合并为双语字幕。

使用前请阅读 [使用说明](docs/使用说明.md) 和 [免责声明](docs/免责声明.md)。本软件会读取视频与字幕，并写入、覆盖或删除字幕文件。

本项目采用 [Apache License 2.0](LICENSE)。版权与许可见 [NOTICE](NOTICE)。

## 工作方式

- **扫描**：优先使用 `ffprobe` 读取字幕轨；没有 `ffprobe` 时回退 `ffmpeg -i`。带超时，单个文件失败不影响其他文件。
- **提取（MKV / WebM）**：优先用内置稀疏解析，只读取块头和目标字幕，跳过音视频数据，不用把整部影片读完；解析失败时自动回退 `ffmpeg`。
- **提取（其他容器）**：MP4、AVI、FLV、RMVB 等使用 `ffmpeg`。
- 稀疏解析在 Linux 上会关闭顺序预读，进度按时间节流，减少 NAS 上的无效 I/O 和 CPU 占用。

## 能力

- 网页操作：浏览目录、选择文件或整个目录、手动改字幕轨、查看进度
- 支持 `.mkv` `.webm` `.mp4` `.m4v` `.mov` `.avi` `.ts` `.m2ts` `.mts` `.wmv` `.asf` `.flv` `.f4v` `.rm` `.rmvb` `.mpg` `.mpeg` `.vob` `.3gp` `.ogv`
- 自动选择简体中文 + 英语文本轨，优先 SRT，避开 ASS 默认轨
- 若视频里已经有对应语言的双语字幕，会标记并跳过，不再生成新文件
- ASS / SSA / WebVTT 会转成纯文本后再合并
- 合成字幕样式可在网页上设置（见下文）
- 待处理列表可勾选，只处理勾选的文件
- 已生成的 `*.chs-eng.srt` / `*.chs-eng.ass` 可跳过
- 处理过程可取消；单个文件失败不影响后续文件
- 图形字幕（PGS、VobSub 等）无法转成文本字幕
- 可配置 Assrt、OpenSubtitles、SubDL、射手，按片名或文件哈希搜索在线字幕
- 支持内封 + 在线、在线 + 在线，以及已是双语的在线字幕
- 在线字幕可做简单时间轴偏移后再合并

直接运行二进制时，系统需要已安装 `ffmpeg`。有 `ffprobe` 时扫描会优先用它。容器镜像已包含这两个工具。

外挂字幕可以预览渲染效果，并在「近似预览」和「播放器效果」之间切换。两种预览都会按句子时长自动切到下一句，也可以点上一句、下一句。近似预览在浏览器里按字幕样式绘制，会显示打字机这类逐字显现。播放器效果用 ffmpeg 的 libass 渲染当前这一句：静止字幕只画一张静帧，打字机、淡入淡出这类随时间变化的效果会播放一小段缓存动画。它不合成视频，也不解码正片；同一句渲染过一次后会走缓存。播放器效果需要带 libass 的 ffmpeg，中文字幕还需要系统里有中文字体。容器镜像已包含一份 TrueType 中文字体。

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

页面分为「转换合并」和「字幕源配置」。

1. 如需在线字幕，先到「字幕源配置」填写密钥并保存。
2. 回到「转换合并」，进入视频目录，可勾选若干文件；不勾选则扫描当前目录。
3. 需要子目录时勾选「包含子目录」，再点「扫描字幕轨」。
4. 扫描过程中按钮会显示进度。单个文件读轨失败或超时，会在列表里标出错误，其余文件继续扫描。
5. 在待处理列表中确认主/副字幕轨，勾选要处理的文件。
6. 按需要打开「输出样式」，再点「开始处理」。
7. 输出文件写在视频旁边，例如 `movie.chs-eng.srt` 或 `movie.chs-eng.ass`。

切换目录、重新选择文件、更改语言或输出格式后，待处理列表会清空，需要重新扫描。

### 在线字幕

1. 在「字幕源配置」填写 Assrt Token、OpenSubtitles API Key、SubDL API Key，并保存。射手只需开启，按视频哈希匹配。
2. 扫描后，在对应文件上点「在线字幕」，右侧会打开合并面板。
3. 可用文件名或自行输入片名搜索。结果会按哈希匹配、季集、语言和下载量排序。
4. 分别选择主/副字幕来源：内封轨道或某条在线结果。压缩包里有多个字幕时，先预览再选文件。
5. 如时间轴不准，可填写毫秒偏移，再点「下载并合并」。

没有内封字幕的视频也可以搜索在线字幕后合并。未配置密钥的源会在搜索结果里给出提示，不影响其他已启用的源。

密钥保存在本机配置目录的 `dualsub/online.json`，也可以用环境变量覆盖：`DUALSUB_ASSRT_TOKEN`、`DUALSUB_OPENSUBTITLES_KEY`、`DUALSUB_OPENSUBTITLES_USER`、`DUALSUB_OPENSUBTITLES_PASSWORD`、`DUALSUB_SUBDL_KEY`。

## 容器方式启动（推荐）

在 NAS 上进入本目录后执行：

```bash
chmod +x scripts/dualsub.sh
VIDEOS_DIR=/volume1/videos ./scripts/dualsub.sh start
```

脚本会构建镜像，并以 `restart: unless-stopped` 在后台运行。默认把宿主机 `/videos` 挂到容器内 `/videos`，端口 `8787`。配置目录（`online.json` 和 `library.db`）会挂到项目目录下的 `config/`，也可以用 `DUALSUB_CONFIG_DIR` 改到 NAS 上的固定路径；目录不存在时脚本会自动创建。请把 `VIDEOS_DIR` 改成 NAS 上的实际视频目录。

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

### 数据与配置目录

程序会写两类数据，容器里都要挂载出来，否则重建容器后会丢失：

| 内容 | 位置 | 说明 |
|---|---|---|
| **配置目录** | `DUALSUB_DATA`；未设置时为系统用户配置目录下的 `dualsub` | 存放下面两个文件 |
| 字幕源密钥 `online.json` | `<配置目录>/online.json` | 设置页里「字幕源配置」保存的 Token / Key |
| **SQLite 索引库** `library.db` | `<配置目录>/library.db`（运行时还会有 `library.db-wal`、`library.db-shm`） | 媒体库索引、字幕记录、设置页里的各项设置、AI 翻译缓存、术语表、文件夹剧集规则、已下载字幕包记录。**请连同 wal / shm 一起备份，不要只拷 `.db`** |
| **字幕库目录** | 设置页「字幕库目录」；默认 `DUALSUB_LIBRARY`，未设置时为 `<第一个视频根目录>/字幕库`（容器内即 `/videos/字幕库`） | 提取、下载、合并后的字幕文件，以及在线字幕包缓存 `_packs/` |

配置目录的默认位置（`DUALSUB_DATA` 未设置时）：

- 容器内（root 用户）：`/root/.config/dualsub`
- Linux：`$XDG_CONFIG_HOME/dualsub`，通常是 `~/.config/dualsub`
- macOS：`~/Library/Application Support/dualsub`
- Windows：`%AppData%\dualsub`

#### Docker 挂载

`docker-compose.yml` 已经挂载了两个目录：

```yaml
volumes:
  - "${VIDEOS_DIR:-/videos}:/videos"                      # 视频；默认的字幕库目录 /videos/字幕库 也在这里
  - "${DUALSUB_CONFIG_DIR:-./config}:/root/.config/dualsub"  # online.json + library.db
```

- `DUALSUB_CONFIG_DIR` 指向宿主机上一个固定目录（例如 `/volume1/docker/dualsub/config`），里面会出现 `online.json` 和 `library.db`。
- 字幕库目录默认在视频目录下，随 `/videos` 一起持久化。如果想把字幕库放在别处，再多挂一个目录，并在设置页把「字幕库目录」改成容器内的这个路径：

```yaml
    environment:
      DUALSUB_LIBRARY: "/library"        # 可选，也可以只在设置页里改
    volumes:
      - "/volume1/subtitles:/library"
```

不用 Compose 时：

```bash
docker run -d --name dualsub --restart unless-stopped \
  -p 8787:8787 \
  -e DUALSUB_ROOT=/videos \
  -v /volume1/videos:/videos \
  -v /volume1/docker/dualsub/config:/root/.config/dualsub \
  dualsub:latest
```

也可以不依赖 `/root/.config`，显式指定配置目录：

```bash
  -e DUALSUB_DATA=/data -v /volume1/docker/dualsub/config:/data
```

注意：

- 视频目录必须可写（至少字幕库目录和「放到视频旁」要写入），不要用 `:ro` 挂载。
- 视频在容器内的路径（`/videos/...`）会记录在 `library.db` 里。以后调整挂载点时，请保持容器内路径不变，否则索引会认为视频缺失，需要重新扫描。
- 同一份 `library.db` 只能同时被一个容器使用。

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
| `DUALSUB_CONFIG_DIR` | `./config` | Compose 挂载的宿主机配置目录，对应容器内 `/root/.config/dualsub`（存放 `online.json` 和 `library.db`） |
| `DUALSUB_DATA` | 系统用户配置目录下的 `dualsub` | 程序实际使用的配置目录，存放 `online.json` 和 `library.db`；容器内默认 `/root/.config/dualsub` |
| `DUALSUB_LIBRARY` | `<第一个根目录>/字幕库` | 字幕库目录的默认值，设置页里可以改 |
| `DUALSUB_PORT` | `8787` | 映射到宿主机的端口 |
| `TZ` | `Asia/Shanghai` | 容器时区 |
| `DUALSUB_ASSRT_TOKEN` | 空 | Assrt API Token |
| `DUALSUB_OPENSUBTITLES_KEY` | 空 | OpenSubtitles API Key |
| `DUALSUB_OPENSUBTITLES_USER` | 空 | OpenSubtitles 用户名，可选 |
| `DUALSUB_OPENSUBTITLES_PASSWORD` | 空 | OpenSubtitles 密码，可选 |
| `DUALSUB_SUBDL_KEY` | 空 | SubDL API Key |

## 使用限制、免责声明与许可

- 功能范围、文件写入方式和当前限制见 [使用说明](docs/使用说明.md)。
- 数据操作、第三方服务和 AI 生成内容的责任边界见 [免责声明](docs/免责声明.md)。
- 本项目以 Apache License 2.0 开源，全文见 [LICENSE](LICENSE)，版权声明见 [NOTICE](NOTICE)。

Apache License 2.0 允许使用、修改和分发，并包含明确的专利授权，适合需要对接模型和外部接口的项目。再分发时请保留许可证和版权声明；修改过的文件需要注明已做更改。软件按现状提供，不附带担保。

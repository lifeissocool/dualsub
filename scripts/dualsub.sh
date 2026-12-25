#!/usr/bin/env bash
# 以后台容器方式管理 dualsub。
# 用法:
#   ./scripts/dualsub.sh start
#   ./scripts/dualsub.sh stop
#   ./scripts/dualsub.sh restart
#   ./scripts/dualsub.sh status
#   ./scripts/dualsub.sh logs
#
# 可覆盖的环境变量:
#   VIDEOS_DIR          宿主机视频目录，默认 /videos
#   DUALSUB_CONFIG_DIR  宿主机配置目录（online.json、library.db），默认项目下的 config/
#   DUALSUB_PORT        宿主机端口，默认 8787
#   IMAGE_NAME          镜像名，默认 dualsub:latest
#   CONTAINER           容器名，默认 dualsub

set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
APP_DIR="$(cd "${SCRIPT_DIR}/.." && pwd)"

IMAGE_NAME="${IMAGE_NAME:-dualsub:latest}"
CONTAINER="${CONTAINER:-dualsub}"
VIDEOS_DIR="${VIDEOS_DIR:-/videos}"
DUALSUB_PORT="${DUALSUB_PORT:-8787}"
# 相对路径按项目目录解析，保证和 docker-compose.yml 默认的 ./config 一致
CONFIG_DIR="${DUALSUB_CONFIG_DIR:-config}"
case "${CONFIG_DIR}" in
  /*) ;;
  *) CONFIG_DIR="${APP_DIR}/${CONFIG_DIR#./}" ;;
esac

need_docker() {
  if ! command -v docker >/dev/null 2>&1; then
    echo "未找到 docker，请先安装 Docker。" >&2
    exit 1
  fi
}

compose() {
  if docker compose version >/dev/null 2>&1; then
    docker compose "$@"
  elif command -v docker-compose >/dev/null 2>&1; then
    docker-compose "$@"
  else
    return 1
  fi
}

ensure_videos_dir() {
  if [[ ! -d "${VIDEOS_DIR}" ]]; then
    echo "视频目录不存在: ${VIDEOS_DIR}" >&2
    echo "请先创建该目录，或设置 VIDEOS_DIR=/你的/视频路径" >&2
    exit 1
  fi
}

ensure_config_dir() {
  if ! mkdir -p "${CONFIG_DIR}" 2>/dev/null; then
    echo "无法创建配置目录: ${CONFIG_DIR}" >&2
    echo "请先手动创建，或设置 DUALSUB_CONFIG_DIR=/你的/配置路径" >&2
    exit 1
  fi
}

start() {
  need_docker
  ensure_videos_dir
  ensure_config_dir
  cd "${APP_DIR}"
  export VIDEOS_DIR DUALSUB_PORT
  export DUALSUB_CONFIG_DIR="${CONFIG_DIR}"
  if docker compose version >/dev/null 2>&1 || command -v docker-compose >/dev/null 2>&1; then
    compose up -d --build
  else
    docker build -t "${IMAGE_NAME}" "${APP_DIR}"
    docker rm -f "${CONTAINER}" >/dev/null 2>&1 || true
    docker run -d \
      --name "${CONTAINER}" \
      --restart unless-stopped \
      -p "${DUALSUB_PORT}:8787" \
      -e DUALSUB_ADDR=":8787" \
      -e DUALSUB_ROOT="/videos" \
      -e TZ="Asia/Shanghai" \
      -v "${VIDEOS_DIR}:/videos" \
      -v "${CONFIG_DIR}:/root/.config/dualsub" \
      "${IMAGE_NAME}"
  fi
  echo "dualsub 已在后台启动"
  echo "视频目录: ${VIDEOS_DIR} -> /videos"
  echo "配置目录: ${CONFIG_DIR} -> /root/.config/dualsub（online.json、library.db）"
  echo "访问地址: http://<NAS地址>:${DUALSUB_PORT}"
}

stop() {
  need_docker
  cd "${APP_DIR}"
  if docker compose version >/dev/null 2>&1 || command -v docker-compose >/dev/null 2>&1; then
    compose down
  else
    docker rm -f "${CONTAINER}" >/dev/null 2>&1 || true
  fi
  echo "dualsub 已停止"
}

status() {
  need_docker
  docker ps -a --filter "name=^${CONTAINER}$" --format 'table {{.Names}}\t{{.Status}}\t{{.Ports}}'
}

logs() {
  need_docker
  docker logs -f --tail=200 "${CONTAINER}"
}

usage() {
  cat <<'EOF'
用法: ./scripts/dualsub.sh <start|stop|restart|status|logs>

  start    构建镜像并在后台启动容器
  stop     停止并移除容器
  restart  重新构建并启动
  status   查看容器状态
  logs     跟踪容器日志

示例:
  VIDEOS_DIR=/volume1/videos DUALSUB_PORT=8787 ./scripts/dualsub.sh start
  DUALSUB_CONFIG_DIR=/volume1/docker/dualsub/config ./scripts/dualsub.sh start
EOF
}

cmd="${1:-}"
case "${cmd}" in
  start) start ;;
  stop) stop ;;
  restart) stop; start ;;
  status) status ;;
  logs) logs ;;
  *) usage; exit 1 ;;
esac

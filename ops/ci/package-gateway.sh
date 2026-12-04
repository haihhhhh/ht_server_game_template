#!/bin/sh
set -eu
cd "$(dirname "$0")/../.."
: "${RUNNER_TEMP:?}" "${IMAGE_TAG:?}" "${RELEASE_DIR:?}"
case "$RELEASE_DIR" in /*) ;; *) echo 'RELEASE_DIR must be absolute' >&2; exit 1 ;; esac
if [ -e "$RELEASE_DIR" ]; then
  echo 'Release directory already exists; refusing to reuse its contents' >&2
  exit 1
fi

# 只将网关程序交给镜像构建器。工作树、日志和本机配置不会进入构建上下文。
work=$(mktemp -d "$RUNNER_TEMP/gateway-package.XXXXXX")
trap 'rm -rf -- "$work"' EXIT
mkdir "$work/image" "$work/release"
install -m 0755 bin/gateway "$work/image/gateway"
docker build --platform linux/amd64 --file ops/ci/gateway.Dockerfile --tag "$IMAGE_TAG" "$work/image"
docker run --rm --network none --read-only "$IMAGE_TAG" -h
docker save --output "$work/release/gateway.tar" "$IMAGE_TAG"
python3 ops/ci/release-manifest.py "$work/release/release.json"
(cd "$work/release" && sha256sum gateway.tar release.json > SHA256SUMS)
# 全部生成成功后才交给后续上传步骤。
mv -T "$work/release" "$RELEASE_DIR"

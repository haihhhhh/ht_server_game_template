#!/bin/sh
set -eu

# 只在当前 Linux/amd64 构建任务的临时目录安装工具，不写入镜像或系统目录。
tools=$(mktemp -d "$RUNNER_TEMP/ht-ci-tools.XXXXXX")
cd "$tools"
mkdir dotnet protoc luban

download() {
  curl --fail --silent --show-error --location --retry 3 --connect-timeout 15 --max-time 300 --output "$2" "$1"
}

download https://go.dev/dl/go1.27.2.linux-amd64.tar.gz go.tar.gz
download https://dotnetcli.blob.core.windows.net/dotnet/Runtime/8.0.33/dotnet-runtime-8.0.33-linux-x64.tar.gz dotnet.tar.gz
download https://github.com/protocolbuffers/protobuf/releases/download/v25.1/protoc-25.1-linux-x86_64.zip protoc.zip
download https://github.com/focus-creative-games/luban/releases/download/v5.1.0/Luban.7z luban.7z

# 所有原包均先校验，再解压与执行。微软发布的是 SHA-512，另三份使用 SHA-256。
sha256sum -c <<'SUMS'
ecbadb99091a3f46e31f5f934b068b1864eafa7995211b39eaddf76996045fe5  go.tar.gz
ed8fca87a11c888fed329d6a59c34c7d436165f662a2c875246ddb1ac2b6dd50  protoc.zip
bac9a1b8d69cfeaa7ef1d8c67b34a007324d1cd158e0b14294521b3879ba5213  luban.7z
SUMS
echo 'b314039d337a8c5c4be6a6f99712a2618cbeb5e1ab7cac7a5c1cbf1c97bd355f5d116b9932a8cfc604ac7849f74638896eba0534892c6518311908aba29b4f7b  dotnet.tar.gz' | sha512sum -c -

tar -xzf go.tar.gz
tar -xzf dotnet.tar.gz -C dotnet
unzip -q protoc.zip -d protoc
7z x -oluban luban.7z >/dev/null
test -f "$tools/luban/Luban/Luban.dll"
"$tools/go/bin/go" version
"$tools/dotnet/dotnet" --list-runtimes
"$tools/protoc/bin/protoc" --version

# 供后续步骤直接调用模板原有的协议、表格和构建脚本。
printf '%s\n' "$tools/go/bin" "$tools/dotnet" >> "$GITHUB_PATH"
{
  echo "GO_EXE=$tools/go/bin/go"
  echo "GOTOOLCHAIN=local"
  echo "DOTNET_ROOT=$tools/dotnet"
  echo "DOTNET_EXE=$tools/dotnet/dotnet"
  echo "PROTOC_EXE=$tools/protoc/bin/protoc"
  echo "LUBAN_DLL=$tools/luban/Luban/Luban.dll"
} >> "$GITHUB_ENV"

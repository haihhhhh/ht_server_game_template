"""登记本轮实际使用的源码、工具以及产物。由模板根目录调用。"""
import hashlib
import json
import os
from pathlib import Path
import subprocess
import sys


def output(*args):
    return subprocess.check_output(args, text=True).strip()


def sha256(path):
    with path.open("rb") as source:
        return hashlib.file_digest(source, "sha256").hexdigest()


def main():
    template = Path.cwd()
    names = ("ht_server_frame", "ht_server_game_template", "ht_server_game_protocol", "ht_server_game_tables")
    commits = {name: output("git", "-C", template.parent / name, "rev-parse", "HEAD") for name in names}
    dotnet = os.environ["DOTNET_EXE"]
    # Luban 5.1.0 打印 --version 后也会返回 1，直接读本次转表所用程序随附的版本信息。
    luban_deps = json.loads(Path(os.environ["LUBAN_DLL"]).with_suffix(".deps.json").read_bytes())
    luban_version, = [name.split("/", 1)[1] for name in luban_deps["libraries"] if name.startswith("Luban/")]
    tools = {
        "go": output(os.environ.get("GO_EXE", "go"), "version"),
        "protoc": output(".tools/protobuf/bin/protoc", "--version"),
        "protoc-gen-go": output(".tools/protobuf/bin/protoc-gen-go", "--version"),
        "dotnet_runtimes": [s.split(" [")[0] for s in output(dotnet, "--list-runtimes").splitlines()],
        "luban": luban_version,
    }
    files = [Path("bin") / target for target in ("gateway", "account", "game", "world", "client")]
    catalog = Path("common/protocol/generated/catalog.json")
    manifest = Path("tables/exported/manifest.json")
    digests = {str(p): sha256(p) for p in (*files, catalog, manifest)}
    for entry in json.loads(manifest.read_bytes())["Files"]:
        name = entry["Name"]
        if Path(name).name != name:
            sys.exit("Invalid table filename in manifest")
        table = manifest.parent / name
        digest = sha256(table)
        if digest != entry["SHA256"]:
            sys.exit(f"Table checksum mismatch: {name}")
        digests[str(table)] = digest
    tag = os.environ["IMAGE_TAG"]
    release = {
        "commits": commits,
        "tools": tools,
        "image": {"tag": tag, "id": output("docker", "image", "inspect", "--format", "{{.Id}}", tag)},
        "sha256": digests,
    }
    Path(sys.argv[1]).write_text(json.dumps(release, indent=2) + "\n", encoding="utf-8")


if __name__ == "__main__":
    main()

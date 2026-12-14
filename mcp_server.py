"""兼容仍指向旧 Python 入口的 MCP 配置，实际服务由 Go 程序提供。"""
from pathlib import Path
import platform
import subprocess
import sys


def main() -> int:
    """启动同目录的 Go MCP，并透传标准输入输出及退出码。"""
    arch = platform.machine()
    arch = {"x86_64": "amd64", "aarch64": "arm64"}.get(arch, arch)
    name = "recycle_mcp.exe" if sys.platform == "win32" else f"recycle_mcp_linux_{arch}"
    return subprocess.call([str(Path(__file__).with_name(name))])


if __name__ == "__main__":
    raise SystemExit(main())

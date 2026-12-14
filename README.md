# move_to_recycle_bin

将文件、目录或符号链接/联结安全移入系统回收站的 stdio MCP 服务（支持 Windows 回收站与 Linux FreeDesktop Trash）。处理链接时仅移动链接本身，不跟随删除目标。

## 工具定义

- 工具名：`move_to_recycle_bin`
- 参数：`paths: string[]`（必填，支持绝对路径或相对路径）

## 构建

需要 Go 1.21+。

### Windows（含 UAC 清单嵌入及 Linux 交叉编译）

```powershell
.\build.ps1
```

仅编译当前平台 MCP 二进制：

```powershell
go build -trimpath -o recycle_mcp.exe ./cmd/recycle_mcp
```

### Linux

```bash
go build -trimpath -o recycle_mcp ./cmd/recycle_mcp
```

## MCP 配置示例

```json
{
  "mcpServers": {
    "move_to_recycle_bin": {
      "command": "/path/to/recycle_mcp",
      "args": []
    }
  }
}
```

## 测试

```bash
go test ./...
```

## License

[MIT](LICENSE)

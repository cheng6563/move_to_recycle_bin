package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"os"
)

const (
	toolName        = "move_to_recycle_bin"
	protocolVersion = "2025-06-18"
)

type itemResult struct {
	Path     string `json:"path"`
	OK       bool   `json:"ok"`
	ExitCode int    `json:"exit_code"`
	Message  string `json:"message"`
}

type batchResult struct {
	ExitCode int          `json:"exit_code"`
	Results  []itemResult `json:"results"`
	Message  string       `json:"message,omitempty"`
}

type request struct {
	ID     json.RawMessage `json:"id,omitempty"`
	Method string          `json:"method"`
	Params json.RawMessage `json:"params"`
}

type toolCall struct {
	Name      string `json:"name"`
	Arguments struct {
		Paths []string `json:"paths"`
	} `json:"arguments"`
}

type response struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Result  any             `json:"result,omitempty"`
	Error   *rpcError       `json:"error,omitempty"`
}

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

type content struct {
	Type string `json:"type"`
	Text string `json:"text"`
}

type toolReply struct {
	Content []content `json:"content"`
	IsError bool      `json:"isError"`
}

var schema = json.RawMessage(`{"type":"object","properties":{"paths":{"type":"array","items":{"type":"string"},"description":"Paths to move (absolute or relative)."}},"required":["paths"]}`)

// outcome 构造单个目录项的回收结果。
func outcome(path string, code int, message string) itemResult {
	return itemResult{Path: path, OK: code == 0, ExitCode: code, Message: message}
}

// summarize 汇总部分成功的结果，优先报告后端执行失败。
func summarize(results []itemResult) batchResult {
	batch := batchResult{Results: results}
	for _, result := range results {
		if result.ExitCode == 3 {
			batch.ExitCode = 3
			break
		}
		if !result.OK {
			batch.ExitCode = 1
		}
	}
	return batch
}

// callReply 将回收结果编码为 MCP 文本内容。
func callReply(batch batchResult) toolReply {
	data, _ := json.MarshalIndent(batch, "", "  ")
	return toolReply{Content: []content{{Type: "text", Text: string(data)}}, IsError: batch.ExitCode != 0}
}

// dispatch 处理 MCP 握手、工具发现和回收请求。
func dispatch(req request) *response {
	if req.ID == nil {
		return nil
	}
	reply := &response{JSONRPC: "2.0", ID: req.ID}
	switch req.Method {
	case "initialize":
		reply.Result = map[string]any{
			"protocolVersion": protocolVersion,
			"capabilities":    map[string]any{"tools": map[string]any{}},
			"serverInfo":      map[string]string{"name": "rm_win", "version": "0.3.0"},
		}
	case "tools/list":
		reply.Result = map[string]any{"tools": []map[string]any{{
			"name": toolName, "description": "Move files, directories, or links to the system recycle bin. Links are moved without following their targets.",
			"inputSchema": schema,
		}}}
	case "ping":
		reply.Result = map[string]any{}
	case "tools/call":
		var call toolCall
		if err := json.Unmarshal(req.Params, &call); err != nil {
			reply.Error = &rpcError{-32602, err.Error()}
			break
		}
		if call.Name != toolName {
			reply.Error = &rpcError{-32602, "Unknown tool: " + call.Name}
			break
		}
		if len(call.Arguments.Paths) == 0 {
			reply.Result = callReply(batchResult{ExitCode: 2, Results: []itemResult{}, Message: "paths must contain at least one path"})
			break
		}
		log.Printf("开始回收 路径=%q", call.Arguments.Paths)
		batch := recycle(call.Arguments.Paths)
		log.Printf("回收完成 退出码=%d 结果=%+v", batch.ExitCode, batch.Results)
		reply.Result = callReply(batch)
	default:
		reply.Error = &rpcError{-32601, "Method not implemented: " + req.Method}
	}
	return reply
}

// serve 按行处理 stdio JSON-RPC，日志写到标准错误。
func serve(input io.Reader, output io.Writer) error {
	scanner := bufio.NewScanner(input)
	scanner.Buffer(make([]byte, 4096), 16*1024*1024)
	encoder := json.NewEncoder(output)
	for scanner.Scan() {
		if len(scanner.Bytes()) == 0 {
			continue
		}
		var req request
		if err := json.Unmarshal(scanner.Bytes(), &req); err != nil {
			log.Printf("回收站请求解析失败 内容=%q 原因=%v", scanner.Bytes(), err)
			continue
		}
		if reply := dispatch(req); reply != nil {
			if err := encoder.Encode(reply); err != nil {
				return err
			}
		}
	}
	return scanner.Err()
}

// main 启动 stdio 回收站 MCP。
func main() {
	log.SetPrefix("[回收站] ")
	log.Print("启动 Go MCP")
	if err := serve(os.Stdin, os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, "[回收站] 服务退出", err)
		os.Exit(1)
	}
}

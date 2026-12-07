package config

import (
	"encoding/json"
	"fmt"
)

// Meta 是 mygo.json 里本程序关心的字段。
// 只解出用得到的，其余键（name/identifier/out/linux...）由 mygo build 自己读。
type Meta struct {
	Name       string `json:"name"`
	Identifier string `json:"identifier"`
	Version    string `json:"version"`
}

// ParseMeta 解析 mygo.json 的内容。
//
// 文件由根目录 main 用 //go:embed 嵌进二进制，这样运行时不需要
// 在用户机器上找这个文件，也不会出现「exe 被拷走了 json 没跟过去」
// 导致版本读不到的情况。
func ParseMeta(data []byte) (Meta, error) {
	var m Meta
	if err := json.Unmarshal(data, &m); err != nil {
		return Meta{}, fmt.Errorf("解析 mygo.json: %w", err)
	}
	if m.Version == "" {
		return Meta{}, fmt.Errorf("mygo.json 缺少 version 字段")
	}
	return m, nil
}

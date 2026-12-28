// genopenapi 把 OpenAPI YAML 规范预生成成紧凑 JSON，避免运行时链接 yaml.v3。
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"

	"go.yaml.in/yaml/v3"
)

func main() {
	in := flag.String("in", "openapi.yaml", "输入 OpenAPI YAML 路径")
	out := flag.String("out", "openapi.json", "输出 JSON 路径")
	flag.Parse()

	data, err := os.ReadFile(*in)
	if err != nil {
		fmt.Fprintf(os.Stderr, "read %s: %v\n", *in, err)
		os.Exit(1)
	}
	var v any
	if err := yaml.Unmarshal(data, &v); err != nil {
		fmt.Fprintf(os.Stderr, "parse yaml: %v\n", err)
		os.Exit(1)
	}
	// json.Marshal 按字典序输出 map key，输出字节确定，可直接提交并与 YAML 字节级比对。
	encoded, err := json.Marshal(v)
	if err != nil {
		fmt.Fprintf(os.Stderr, "marshal json: %v\n", err)
		os.Exit(1)
	}
	if err := os.WriteFile(*out, encoded, 0o644); err != nil {
		fmt.Fprintf(os.Stderr, "write %s: %v\n", *out, err)
		os.Exit(1)
	}
}

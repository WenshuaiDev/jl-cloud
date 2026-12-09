// MQTT Broker POC harness。
// 对 EMQX / VerneMQ 执行同一套行为验证：QoS、离线消息、会话恢复、
// 重连风暴、顺序性、retained、共享订阅、补传风暴。
//
// 用法：harness -broker emqx -test all
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"time"
)

// Result 单个测试项结果。
type Result struct {
	ID      string         `json:"id"`
	Title   string         `json:"title"`
	Metrics map[string]any `json:"metrics"`
	Verdict string         `json:"verdict"`
	Detail  string         `json:"detail"`
}

type Report struct {
	Broker      string   `json:"broker"`
	StartedAt   string   `json:"started_at"`
	Results     []Result `json:"results"`
}

func main() {
	broker := flag.String("broker", "emqx", "emqx|vernemq")
	test := flag.String("test", "all", "all|M1..M9")
	host := flag.String("host", "localhost", "broker host")
	out := flag.String("out", "", "结果 JSON 输出")
	flag.Parse()

	cfg := Config{
		Host: *host,
		Port: 1883,
	}

	rep := &Report{Broker: *broker, StartedAt: time.Now().Format(time.RFC3339)}
	run := func(id, title string, fn func(Config) (map[string]any, string, string)) {
		m, verdict, detail := fn(cfg)
		if m == nil {
			m = map[string]any{}
		}
		rep.Results = append(rep.Results, Result{ID: id, Title: title, Metrics: m, Verdict: verdict, Detail: detail})
		fmt.Printf("[%s] %-42s %s\n", id, title, verdict)
	}

	all := *test == "all"
	if all || *test == "M1" {
		run("M1", "QoS 0/1/2 收发正确性与往返延迟", TestM1QoS)
	}
	if all || *test == "M2" {
		run("M2", "持久会话离线消息（QoS1 订阅）", TestM2OfflineQueue)
	}
	if all || *test == "M3" {
		run("M3", "QoS0 订阅的离线行为（规范：不应投递）", TestM3OfflineQoS0)
	}
	if all || *test == "M4" {
		run("M4", "重连风暴：300 客户端同时断开重连", TestM4ReconnectStorm)
	}
	if all || *test == "M5" {
		run("M5", "单主题消息顺序性", TestM5Ordering)
	}
	if all || *test == "M6" {
		run("M6", "retained 消息行为", TestM6Retained)
	}
	if all || *test == "M7" {
		run("M7", "共享订阅（消费负载均衡）", TestM7SharedSub)
	}
	if all || *test == "M8" {
		run("M8", "Broker 监控指标端点可用性", TestM8Metrics)
	}
	if all || *test == "M9" {
		run("M9", "补传风暴：离线重连后突发上行", TestM9BackfillStorm)
	}

	if *out != "" {
		data, _ := json.MarshalIndent(rep, "", "  ")
		if err := os.WriteFile(*out, data, 0644); err != nil {
			fmt.Println("写入失败:", err)
			os.Exit(1)
		}
		fmt.Println("结果已写入", *out)
	}
}

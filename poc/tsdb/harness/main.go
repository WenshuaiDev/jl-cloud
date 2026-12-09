// TSDB POC harness：对三个候选时序库执行统一的语义与性能实验。
//
// 用法：
//   harness -db timescale -suite all -out ../results/timescaledb.json
//   harness -db tdengine  -suite correctness
//   harness -db iotdb     -suite perf
package main

import (
	"flag"
	"fmt"
	"os"

	"github.com/jl-cloud/poc-tsdb/adapter"
	"github.com/jl-cloud/poc-tsdb/tests"
)

func main() {
	db := flag.String("db", "", "timescale|tdengine|iotdb")
	suite := flag.String("suite", "all", "correctness|perf|all")
	out := flag.String("out", "", "结果 JSON 输出路径")
	flag.Parse()

	var store adapter.Store
	switch *db {
	case "timescale":
		store = adapter.NewTimescale(envOr("TS_DSN", "postgres://postgres:postgres@localhost:5432/poc?sslmode=disable"))
	case "tdengine":
		store = adapter.NewTDengineStore(envOr("TD_DSN", "root:taosdata@ws(localhost:6041)/"))
	case "iotdb":
		store = adapter.NewIoTDBStore(envOr("IOTDB_HOST", "localhost"), envOr("IOTDB_PORT", "6667"))
	default:
		fmt.Println("必须指定 -db timescale|tdengine|iotdb")
		os.Exit(2)
	}

	if err := store.Connect(); err != nil {
		fmt.Println("连接失败:", err)
		os.Exit(1)
	}
	defer store.Close()

	runner := tests.NewRunner(store)
	switch *suite {
	case "correctness":
		runner.RunCorrectness()
	case "perf":
		runner.RunPerf()
	case "storage":
		runner.RunStorageLoad()
	case "all":
		runner.RunCorrectness()
		runner.RunPerf()
	}

	if *out != "" {
		if err := runner.Save(*out); err != nil {
			fmt.Println("保存结果失败:", err)
			os.Exit(1)
		}
		fmt.Println("结果已写入", *out)
	}
}

func envOr(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

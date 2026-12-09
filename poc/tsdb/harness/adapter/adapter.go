// Package adapter 定义时序库的统一抽象，三个候选库各自实现。
// 注意：该抽象只为 POC 语义对比服务，不代表生产写入层接口设计。
package adapter

import (
	"github.com/jl-cloud/poc-tsdb/gen"
)

// WriteResult 记录一次写入批的处置结果。
type WriteResult struct {
	Attempted  int    // 尝试写入点数
	Affected   int    // 数据库报告实际写入的行数
	Err        error  // 写错误（部分库对重复键报错）
	ErrString  string // 错误原文（截断），用于记录各库重复键报错形态
	DurationMs int64
	Note      string // 实现路径备注
}

// ConflictCheck 是一次"比对已存储值"操作的结果。
// 该操作是写入侧冲突检测（设计文档路径③）的成本载体。
type ConflictCheck struct {
	Checked    int // 比对的输入点数
	NotFound   int // 键不存在（此前未写入）
	Duplicates int // 同键同值：幂等重试
	Conflicts  int // 同键异值：真冲突，应进旁路
	DurationMs int64
}

// Store 是 POC 对各时序库要求的能力集。
type Store interface {
	Name() string

	// Connect 建立连接并初始化 schema（建库/建表/超表）。
	Connect() error
	// Reset 清空所有数据，恢复到空 schema 状态。
	Reset() error
	Close() error

	// WriteNaive 朴素写入：不做任何幂等/冲突处理，直接插入。
	// 用于观察各库对重复键、乱序的原生行为。
	WriteNaive(batch []gen.Point) WriteResult

	// WriteFWW 以"首值不可变"为目标写入：同键已存在时不得覆盖先写值。
	// 各库用其最优机制实现（唯一约束/条件写入/读前检测等），
	// 实现路径与成本本身就是 POC 结论的一部分。
	WriteFWW(batch []gen.Point) WriteResult

	// DetectConflicts 将 batch 与已存储值比对，不写数据。
	// 用于测量写入侧冲突检测的成本与可行性。
	DetectConflicts(batch []gen.Point) ConflictCheck

	// CountAt 返回指定序列在精确时间戳上的行数。
	CountAt(series string, ts int64) (int, error)
	// ReadAt 读取指定序列精确时间戳的全部行。
	ReadAt(series string, ts int64) ([]gen.Point, error)
	// CountSeries 返回序列的总行数。
	CountSeries(series string) (int64, error)
	// CountAll 返回全库总行数（POC schema 范围内）。
	CountAll() (int64, error)

	// QueryRange 单序列时间范围查询。
	QueryRange(series string, startMs, endMs int64) ([]gen.Point, error)
	// QueryLatest 单序列最新值。
	QueryLatest(series string) (gen.Point, error)
	// QueryAvgMulti 多序列范围均值聚合（模拟多通道聚合查询）。
	QueryAvgMulti(series []string, startMs, endMs int64) (map[string]float64, error)

	// StorageBytes POC 数据占用的磁盘字节数（尽量表级精确）。
	StorageBytes() (int64, error)
}

// ChunkPoints 按 size 切分批，供各 adapter 使用。
func ChunkPoints(batch []gen.Point, size int) [][]gen.Point {
	var out [][]gen.Point
	for i := 0; i < len(batch); i += size {
		end := i + size
		if end > len(batch) {
			end = len(batch)
		}
		out = append(out, batch[i:end])
	}
	return out
}

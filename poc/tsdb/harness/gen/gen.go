// Package gen 生成桥梁健康监测场景的仿真数据点。
// 场景设定参照总体设计文档第 23 章：采集站（DAU）挂在桥梁上，
// 每个采集站带若干通道（加速度/应变/位移/温度），按固定频率上报。
package gen

import (
	"fmt"
	"math/rand"
)

// Point 是一个标准化遥测点，对应设计文档中信封内的单个通道值。
// 键 = (Series, Time)。Series 携带 deviceId/channelId。
type Point struct {
	Series  string  // 例：dev001/ch03
	Time    int64   // eventTime，epoch 毫秒
	Value   float64 // 通道值
	Quality uint32  // 质量码 bitmask
}

const (
	QValid         = 0
	QOutOfOrder    = 1 << 9
	QRetransmitted = 1 << 7
)

// Spec 描述一次仿真生成的规模。
type Spec struct {
	Devices      int   // 采集站数量
	ChansPerDev  int   // 每站通道数
	SamplesPerCh int   // 每通道样本数
	IntervalMs   int64 // 采样间隔（毫秒），如 1000 = 1Hz
	StartMs      int64 // 起始 eventTime
	Seed         int64 // 随机种子，保证可复现
}

func DefaultSpec() Spec {
	return Spec{
		Devices:      20,
		ChansPerDev:  8,
		SamplesPerCh: 2000,
		IntervalMs:   1000,
		StartMs:      1700000000000,
		Seed:         42,
	}
}

// Series 返回全部序列名，顺序确定。
func (s Spec) Series() []string {
	out := make([]string, 0, s.Devices*s.ChansPerDev)
	for d := 0; d < s.Devices; d++ {
		for c := 0; c < s.ChansPerDev; c++ {
			out = append(out, fmt.Sprintf("dev%03d/ch%02d", d, c))
		}
	}
	return out
}

// valueAt 生成确定性的仿真值：基线漂移 + 周期分量 + 轻微噪声。
// 同一 (seriesIdx, sampleIdx) 永远产出同一值，保证重复写测试的"同值"语义。
func valueAt(rngBase, seriesIdx, sampleIdx int64) float64 {
	t := float64(sampleIdx)
	base := 20.0 + float64(seriesIdx%7)*3.0
	periodic := 2.5 * sinApprox(t/120.0+float64(seriesIdx))
	noise := float64((rngBase+seriesIdx*7919+sampleIdx*104729)%1000) / 1000.0 * 0.2
	return base + periodic + noise
}

func sinApprox(x float64) float64 {
	// 简单周期函数，避免引入 math 的浮点不可重现性争议；此处仅用于造数。
	x = x - float64(int64(x/(2*3.141592653589793)))*2*3.141592653589793
	return sinTaylor(x)
}

func sinTaylor(x float64) float64 {
	term, sum := x, x
	for i := 1; i <= 9; i++ {
		term *= -x * x / float64((2*i)*(2*i+1))
		sum += term
	}
	return sum
}

// Batch 生成正常顺序数据：按时间推进，每个时间点包含所有序列的点。
func Batch(s Spec) []Point {
	total := s.Devices * s.ChansPerDev * s.SamplesPerCh
	out := make([]Point, 0, total)
	series := s.Series()
	for i := 0; i < s.SamplesPerCh; i++ {
		ts := s.StartMs + int64(i)*s.IntervalMs
		for si := range series {
			out = append(out, Point{
				Series:  series[si],
				Time:    ts,
				Value:   valueAt(s.Seed, int64(si), int64(i)),
				Quality: QValid,
			})
		}
	}
	return out
}

// Duplicates 对已有批次做"同键同值"重复副本，模拟至少一次投递的重试。
// dupRatio 为重复比例（0~1），返回新增重复点（乱序打散）。
func DupCopies(points []Point, dupRatio float64, seed int64) []Point {
	r := rand.New(rand.NewSource(seed))
	n := int(float64(len(points)) * dupRatio)
	out := make([]Point, 0, n)
	for i := 0; i < n; i++ {
		out = append(out, points[r.Intn(len(points))])
	}
	return out
}

// Conflicts 对已有批次生成"同键异值"冲突点：同 Series+Time，值偏移 +5。
func ConflictCopies(points []Point, ratio float64, seed int64) []Point {
	r := rand.New(rand.NewSource(seed))
	n := int(float64(len(points)) * ratio)
	out := make([]Point, 0, n)
	for i := 0; i < n; i++ {
		p := points[r.Intn(len(points))]
		p.Value += 5.0
		out = append(out, p)
	}
	return out
}

// Shuffle 打乱点顺序（用于乱序写入测试），不改变内容。
func Shuffle(points []Point, seed int64) []Point {
	r := rand.New(rand.NewSource(seed))
	out := make([]Point, len(points))
	copy(out, points)
	r.Shuffle(len(out), func(i, j int) { out[i], out[j] = out[j], out[i] })
	return out
}

// BackfillBatch 生成"补传"场景：时间戳比 mainStart 早 gapMs 的历史数据。
// 模拟设备断网 1 小时后恢复、批量补传缺口数据。
func BackfillBatch(s Spec, gapPoints int) []Point {
	s2 := s
	s2.StartMs = s.StartMs - int64(gapPoints)*s.IntervalMs
	s2.SamplesPerCh = gapPoints
	out := Batch(s2)
	for i := range out {
		out[i].Quality = QRetransmitted
	}
	return out
}

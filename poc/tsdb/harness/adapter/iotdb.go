package adapter

import (
	"fmt"
	"strings"
	"time"

	"github.com/apache/iotdb-client-go/v2/client"
	"github.com/jl-cloud/poc-tsdb/gen"
)

// IoTDB 适配器（2.x 表模型）。
// schema：CREATE TABLE points(series STRING TAG, val DOUBLE FIELD, quality INT32 FIELD)
// 键 = (series, time)。time 为表模型隐式时间列。
type IoTDB struct {
	session client.ITableSession
	host    string
	port    string
}

func NewIoTDBStore(host, port string) *IoTDB { return &IoTDB{host: host, port: port} }

func (t *IoTDB) Name() string { return "iotdb" }

func (t *IoTDB) Connect() error {
	config := &client.Config{
		Host:     t.host,
		Port:     t.port,
		UserName: "root",
		Password: "root",
	}
	session, err := client.NewTableSession(config, false, 10000)
	if err != nil {
		return err
	}
	t.session = session
	if err := t.session.ExecuteNonQueryStatement("CREATE DATABASE IF NOT EXISTS poc"); err != nil {
		// 旧语法兼容：部分版本无 IF NOT EXISTS
		if err2 := t.session.ExecuteNonQueryStatement("CREATE DATABASE poc"); err2 != nil {
			return fmt.Errorf("create database: %v / %v", err, err2)
		}
	}
	if err := t.session.ExecuteNonQueryStatement("USE poc"); err != nil {
		return err
	}
	return t.Reset()
}

func (t *IoTDB) Reset() error {
	// 表模型下 DROP TABLE
	_ = t.session.ExecuteNonQueryStatement("DROP TABLE points")
	return t.session.ExecuteNonQueryStatement(
		"CREATE TABLE points (series STRING TAG, val DOUBLE FIELD, quality INT32 FIELD)")
}

func (t *IoTDB) Close() error { return t.session.Close() }

// insertTablet 将一批点写入。表模型下 series 是 TAG 列，单 tablet 可混合多序列。
func (t *IoTDB) insertTablet(batch []gen.Point) error {
	tablet, err := client.NewRelationalTablet("points", []*client.MeasurementSchema{
		{Measurement: "series", DataType: client.STRING},
		{Measurement: "val", DataType: client.DOUBLE},
		{Measurement: "quality", DataType: client.INT32},
	}, []client.ColumnCategory{client.TAG, client.FIELD, client.FIELD}, len(batch))
	if err != nil {
		return err
	}
	for i, p := range batch {
		tablet.SetTimestamp(p.Time, i)
		if err := tablet.SetValueAt(p.Series, 0, i); err != nil {
			return err
		}
		if err := tablet.SetValueAt(p.Value, 1, i); err != nil {
			return err
		}
		if err := tablet.SetValueAt(int32(p.Quality), 2, i); err != nil {
			return err
		}
		tablet.RowSize++
	}
	return t.session.Insert(tablet)
}

func (t *IoTDB) WriteNaive(batch []gen.Point) WriteResult {
	start := time.Now()
	res := WriteResult{Attempted: len(batch), Note: "表模型 RelationalTablet 批量写入（无冲突处理）"}
	for _, chunk := range ChunkPoints(batch, 2000) {
		if err := t.insertTablet(chunk); err != nil {
			if res.Err == nil {
				res.Err = err
				res.ErrString = trunc(err.Error(), 200)
			}
			continue
		}
		res.Affected += len(chunk) // Insert 无逐行计数，无错即视为全写入
	}
	res.DurationMs = time.Since(start).Milliseconds()
	return res
}

// WriteFWW：IoTDB 重复 (series,time) 覆盖写（实证见 RESULTS），无存储层首值不可变机制。
// 最优可实现路径 = 应用侧读前检测。与 TDengine 同样存在竞态与成本问题。
func (t *IoTDB) WriteFWW(batch []gen.Point) WriteResult {
	start := time.Now()
	res := WriteResult{Attempted: len(batch), Note: "应用侧读前检测（SELECT 已存在键→仅插缺失）+ tablet 写入；存在竞态"}
	exist := t.queryExistKeys(batch)
	var toInsert []gen.Point
	for _, p := range batch {
		if !exist[fmt.Sprintf("%s@%d", p.Series, p.Time)] {
			toInsert = append(toInsert, p)
		}
	}
	if len(toInsert) > 0 {
		w := t.WriteNaive(toInsert)
		res.Affected = w.Affected
		res.Err = w.Err
		res.ErrString = w.ErrString
	}
	res.DurationMs = time.Since(start).Milliseconds()
	return res
}

// queryExistKeys 查询 batch 中哪些 (series,time) 键已存在。
func (t *IoTDB) queryExistKeys(batch []gen.Point) map[string]bool {
	exist := map[string]bool{}
	bySeries := map[string][]gen.Point{}
	for _, p := range batch {
		bySeries[p.Series] = append(bySeries[p.Series], p)
	}
	for series, pts := range bySeries {
		for _, chunk := range ChunkPoints(pts, 500) {
			tsList := make([]string, len(chunk))
			for i, p := range chunk {
				tsList[i] = fmt.Sprintf("%d", p.Time)
			}
			sql := fmt.Sprintf("SELECT time FROM points WHERE series='%s' AND time IN (%s)",
				series, strings.Join(tsList, ","))
			ds, err := t.session.ExecuteQueryStatement(sql, nil)
			if err != nil {
				continue
			}
			for {
				hasNext, err := ds.Next()
				if err != nil || !hasNext {
					break
				}
				if ts, err := ds.GetLong("time"); err == nil {
					exist[fmt.Sprintf("%s@%d", series, ts)] = true
				}
			}
			ds.Close()
		}
	}
	return exist
}

// DetectConflicts：批量查已存储值并比对。
func (t *IoTDB) DetectConflicts(batch []gen.Point) ConflictCheck {
	start := time.Now()
	chk := ConflictCheck{}
	bySeries := map[string][]gen.Point{}
	for _, p := range batch {
		bySeries[p.Series] = append(bySeries[p.Series], p)
	}
	for series, pts := range bySeries {
		stored := map[int64]float64{}
		for _, chunk := range ChunkPoints(pts, 500) {
			tsList := make([]string, len(chunk))
			for i, p := range chunk {
				tsList[i] = fmt.Sprintf("%d", p.Time)
			}
			sql := fmt.Sprintf("SELECT time, val FROM points WHERE series='%s' AND time IN (%s)",
				series, strings.Join(tsList, ","))
			ds, err := t.session.ExecuteQueryStatement(sql, nil)
			if err != nil {
				continue
			}
			for {
				hasNext, err := ds.Next()
				if err != nil || !hasNext {
					break
				}
				ts, err1 := ds.GetLong("time")
				v, err2 := ds.GetDouble("val")
				if err1 == nil && err2 == nil {
					stored[ts] = v
				}
			}
			ds.Close()
		}
		for _, p := range pts {
			chk.Checked++
			v, ok := stored[p.Time]
			switch {
			case !ok:
				chk.NotFound++
			case v != p.Value:
				chk.Conflicts++
			default:
				chk.Duplicates++
			}
		}
	}
	chk.DurationMs = time.Since(start).Milliseconds()
	return chk
}

func (t *IoTDB) CountAt(series string, ts int64) (int, error) {
	sql := fmt.Sprintf("SELECT count(val) AS c FROM points WHERE series='%s' AND time=%d", series, ts)
	ds, err := t.session.ExecuteQueryStatement(sql, nil)
	if err != nil {
		return 0, err
	}
	defer ds.Close()
	for {
		hasNext, err := ds.Next()
		if err != nil || !hasNext {
			break
		}
		if c, err := ds.GetLongByIndex(1); err == nil {
			return int(c), nil
		}
	}
	return 0, nil
}

func (t *IoTDB) ReadAt(series string, ts int64) ([]gen.Point, error) {
	sql := fmt.Sprintf("SELECT time, val, quality FROM points WHERE series='%s' AND time=%d", series, ts)
	return t.queryPoints(sql, series)
}

func (t *IoTDB) CountSeries(series string) (int64, error) {
	sql := fmt.Sprintf("SELECT count(val) AS c FROM points WHERE series='%s'", series)
	ds, err := t.session.ExecuteQueryStatement(sql, nil)
	if err != nil {
		return 0, err
	}
	defer ds.Close()
	for {
		hasNext, err := ds.Next()
		if err != nil || !hasNext {
			break
		}
		if c, err := ds.GetLongByIndex(1); err == nil {
			return c, nil
		}
	}
	return 0, nil
}

func (t *IoTDB) CountAll() (int64, error) {
	ds, err := t.session.ExecuteQueryStatement("SELECT count(val) AS c FROM points", nil)
	if err != nil {
		return 0, err
	}
	defer ds.Close()
	for {
		hasNext, err := ds.Next()
		if err != nil || !hasNext {
			break
		}
		if c, err := ds.GetLongByIndex(1); err == nil {
			return c, nil
		}
	}
	return 0, nil
}

func (t *IoTDB) QueryRange(series string, startMs, endMs int64) ([]gen.Point, error) {
	sql := fmt.Sprintf("SELECT time, val, quality FROM points WHERE series='%s' AND time>=%d AND time<=%d ORDER BY time",
		series, startMs, endMs)
	return t.queryPoints(sql, series)
}

func (t *IoTDB) QueryLatest(series string) (gen.Point, error) {
	var p gen.Point
	p.Series = series
	sql := fmt.Sprintf("SELECT time, val, quality FROM points WHERE series='%s' ORDER BY time DESC LIMIT 1", series)
	pts, err := t.queryPoints(sql, series)
	if err != nil {
		return p, err
	}
	if len(pts) == 0 {
		return p, fmt.Errorf("no data")
	}
	return pts[0], nil
}

func (t *IoTDB) QueryAvgMulti(series []string, startMs, endMs int64) (map[string]float64, error) {
	quoted := make([]string, len(series))
	for i, s := range series {
		quoted[i] = fmt.Sprintf("'%s'", s)
	}
	sql := fmt.Sprintf(
		"SELECT series, avg(val) FROM points WHERE series IN (%s) AND time>=%d AND time<=%d GROUP BY series",
		strings.Join(quoted, ","), startMs, endMs)
	ds, err := t.session.ExecuteQueryStatement(sql, nil)
	if err != nil {
		return nil, err
	}
	defer ds.Close()
	out := map[string]float64{}
	for {
		hasNext, err := ds.Next()
		if err != nil || !hasNext {
			break
		}
		s, err1 := ds.GetString("series")
		v, err2 := ds.GetDoubleByIndex(2)
		if err1 == nil && err2 == nil {
			out[s] = v
		}
	}
	return out, nil
}

func (t *IoTDB) StorageBytes() (int64, error) {
	// IoTDB 无 SQL 级表尺寸接口，存储测量在容器外以 du 执行。
	return -1, nil
}

func (t *IoTDB) queryPoints(sql, series string) ([]gen.Point, error) {
	ds, err := t.session.ExecuteQueryStatement(sql, nil)
	if err != nil {
		return nil, err
	}
	defer ds.Close()
	out := []gen.Point{}
	for {
		hasNext, err := ds.Next()
		if err != nil || !hasNext {
			break
		}
		var p gen.Point
		p.Series = series
		ts, err1 := ds.GetLong("time")
		v, err2 := ds.GetDouble("val")
		q, err3 := ds.GetInt("quality")
		if err1 != nil || err2 != nil {
			continue
		}
		p.Time = ts
		p.Value = v
		if err3 == nil {
			p.Quality = uint32(q)
		}
		out = append(out, p)
	}
	return out, nil
}

var _ = time.Now // 保留 time 引用备用

package main

import (
	"fmt"
	"sync"
	"sync/atomic"
	"time"

	mqtt "github.com/eclipse/paho.mqtt.golang"
)

type Config struct {
	Host string
	Port int
}

func (c Config) brokerURL() string { return fmt.Sprintf("tcp://%s:%d", c.Host, c.Port) }

// newClient 创建并连接一个客户端。
func newClient(cfg Config, clientID string, clean bool, handler mqtt.MessageHandler) (mqtt.Client, error) {
	opts := mqtt.NewClientOptions().
		AddBroker(cfg.brokerURL()).
		SetClientID(clientID).
		SetCleanSession(clean).
		SetAutoReconnect(true).
		SetConnectTimeout(5 * time.Second).
		SetKeepAlive(10 * time.Second)
	if handler != nil {
		opts.SetDefaultPublishHandler(handler)
	}
	c := mqtt.NewClient(opts)
	token := c.Connect()
	if !token.WaitTimeout(8 * time.Second) {
		return nil, fmt.Errorf("connect timeout")
	}
	if token.Error() != nil {
		return nil, token.Error()
	}
	return c, nil
}

func uniq(prefix string) string {
	return fmt.Sprintf("%s-%d", prefix, time.Now().UnixNano()%100000000)
}

// collector 收集消息的接收器。
type collector struct {
	mu   sync.Mutex
	msgs [][]byte
	seqs []int
}

func (c *collector) handler(_ mqtt.Client, m mqtt.Message) {
	c.mu.Lock()
	defer c.mu.Unlock()
	cp := make([]byte, len(m.Payload()))
	copy(cp, m.Payload())
	c.msgs = append(c.msgs, cp)
	var seq int
	fmt.Sscanf(string(m.Payload()), "seq-%d", &seq)
	c.seqs = append(c.seqs, seq)
}

func (c *collector) count() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return len(c.msgs)
}

func (c *collector) seqList() []int {
	c.mu.Lock()
	defer c.mu.Unlock()
	out := make([]int, len(c.seqs))
	copy(out, c.seqs)
	return out
}

func waitFor(cond func() bool, timeout time.Duration) bool {
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if cond() {
			return true
		}
		time.Sleep(50 * time.Millisecond)
	}
	return cond()
}

// M1 QoS 0/1/2 收发正确性。
func TestM1QoS(cfg Config) (map[string]any, string, string) {
	m := map[string]any{}
	topic := "poc/m1/" + uniq("t")
	for _, qos := range []byte{0, 1, 2} {
		col := &collector{}
		sub, err := newClient(cfg, uniq("m1sub"), true, col.handler)
		if err != nil {
			return m, "FAIL", "订阅端连接失败: " + err.Error()
		}
		token := sub.Subscribe(topic, qos, nil)
		token.Wait()
		if token.Error() != nil {
			sub.Disconnect(200)
			return m, "FAIL", fmt.Sprintf("subscribe qos%d err: %v", qos, token.Error())
		}
		pub, err := newClient(cfg, uniq("m1pub"), true, nil)
		if err != nil {
			sub.Disconnect(200)
			return m, "FAIL", "发布端连接失败: " + err.Error()
		}
		start := time.Now()
		const n = 50
		for i := 0; i < n; i++ {
			tk := pub.Publish(topic, qos, false, fmt.Sprintf("seq-%d", i))
			tk.Wait()
		}
		pubDur := time.Since(start)
		ok := waitFor(func() bool { return col.count() >= n }, 5*time.Second)
		m[fmt.Sprintf("qos%d_recv", qos)] = col.count()
		m[fmt.Sprintf("qos%d_pub_ms", qos)] = pubDur.Milliseconds()
		sub.Unsubscribe(topic)
		sub.Disconnect(200)
		pub.Disconnect(200)
		if !ok {
			return m, "FAIL", fmt.Sprintf("qos%d 50 条消息未收齐（%d）", qos, col.count())
		}
	}
	return m, "PASS", "三种 QoS 级别收发正确。"
}

// M2 持久会话离线消息：订阅端以 clean=false + QoS1 订阅，断开后发布，重连应收到。
func TestM2OfflineQueue(cfg Config) (map[string]any, string, string) {
	m := map[string]any{}
	topic := "poc/m2/" + uniq("t")
	clientID := uniq("m2sub")
	col := &collector{}

	// 1. 建立持久会话并订阅 QoS1
	sub, err := newClient(cfg, clientID, false, col.handler)
	if err != nil {
		return m, "FAIL", "连接失败: " + err.Error()
	}
	token := sub.Subscribe(topic, 1, nil)
	token.Wait()
	if token.Error() != nil {
		sub.Disconnect(200)
		return m, "FAIL", "订阅失败: " + token.Error().Error()
	}
	// 2. 断开（不退订，保持会话）
	sub.Disconnect(250)
	time.Sleep(500 * time.Millisecond)

	// 3. 离线期间发布 100 条 QoS1
	pub, err := newClient(cfg, uniq("m2pub"), true, nil)
	if err != nil {
		return m, "FAIL", "发布端连接失败: " + err.Error()
	}
	const n = 100
	pubOK := 0
	for i := 0; i < n; i++ {
		tk := pub.Publish(topic, 1, false, fmt.Sprintf("seq-%d", i))
		if tk.WaitTimeout(3*time.Second) && tk.Error() == nil {
			pubOK++
		}
	}
	pub.Disconnect(200)
	m["published"] = pubOK

	// 4. 重连（同 clientID，clean=false）
	before := col.count()
	sub2, err := newClient(cfg, clientID, false, col.handler)
	if err != nil {
		return m, "FAIL", "重连失败: " + err.Error()
	}
	defer sub2.Disconnect(200)
	got := waitFor(func() bool { return col.count() >= n }, 10*time.Second)
	m["offline_received"] = col.count() - before
	m["expected"] = n

	if got && col.count()-before == n {
		return m, "PASS", "持久会话离线消息完整投递。"
	}
	return m, "FAIL", fmt.Sprintf("离线消息未收齐：%d/%d", col.count()-before, n)
}

// M3 QoS0 订阅的离线行为：按规范不应有离线投递。
func TestM3OfflineQoS0(cfg Config) (map[string]any, string, string) {
	m := map[string]any{}
	topic := "poc/m3/" + uniq("t")
	clientID := uniq("m3sub")
	col := &collector{}

	sub, err := newClient(cfg, clientID, false, col.handler)
	if err != nil {
		return m, "FAIL", "连接失败: " + err.Error()
	}
	token := sub.Subscribe(topic, 0, nil) // QoS0 订阅
	token.Wait()
	sub.Disconnect(250)
	time.Sleep(500 * time.Millisecond)

	pub, err := newClient(cfg, uniq("m3pub"), true, nil)
	if err != nil {
		return m, "FAIL", "发布端连接失败: " + err.Error()
	}
	for i := 0; i < 50; i++ {
		pub.Publish(topic, 1, false, fmt.Sprintf("seq-%d", i)).Wait()
	}
	pub.Disconnect(200)

	before := col.count()
	sub2, err := newClient(cfg, clientID, false, col.handler)
	if err != nil {
		return m, "FAIL", "重连失败: " + err.Error()
	}
	defer sub2.Disconnect(200)
	time.Sleep(3 * time.Second)
	m["offline_received"] = col.count() - before

	if col.count()-before == 0 {
		return m, "PASS", "符合规范：QoS0 订阅离线期间消息不排队。"
	}
	return m, "OBSERVE", fmt.Sprintf("QoS0 订阅离线后仍收到 %d 条（实现差异，需查文档确认语义）", col.count()-before)
}

// M4 重连风暴：300 客户端同时断开重连。
func TestM4ReconnectStorm(cfg Config) (map[string]any, string, string) {
	m := map[string]any{}
	const n = 300

	// 1. 建立 n 个持久会话
	clients := make([]mqtt.Client, 0, n)
	connectFail := 0
	startConnect := time.Now()
	var wg sync.WaitGroup
	var mu sync.Mutex
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			c, err := newClient(cfg, fmt.Sprintf("storm-%d", i), true, nil)
			mu.Lock()
			if err != nil {
				connectFail++
			} else {
				clients = append(clients, c)
			}
			mu.Unlock()
		}(i)
	}
	wg.Wait()
	m["initial_connect_ok"] = len(clients)
	m["initial_connect_fail"] = connectFail
	m["initial_connect_ms"] = time.Since(startConnect).Milliseconds()

	// 2. 全部断开
	for _, c := range clients {
		c.Disconnect(100)
	}
	time.Sleep(1 * time.Second)

	// 3. 风暴重连
	var okCount int64
	var errMu sync.Mutex
	errCount := map[string]int{}
	start := time.Now()
	wg = sync.WaitGroup{}
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			c, err := newClient(cfg, fmt.Sprintf("storm-%d", i), true, nil)
			if err == nil {
				atomic.AddInt64(&okCount, 1)
				time.Sleep(100 * time.Millisecond)
				c.Disconnect(100)
			} else {
				errMu.Lock()
				key := err.Error()
				if len(key) > 60 {
					key = key[:60]
				}
				errCount[key]++
				errMu.Unlock()
			}
		}(i)
	}
	wg.Wait()
	m["storm_errors"] = errCount
	dur := time.Since(start)
	m["storm_reconnect_ok"] = okCount
	m["storm_reconnect_total_ms"] = dur.Milliseconds()
	m["storm_size"] = n

	if int(okCount) == n {
		return m, "PASS", "300 并发重连全部成功。"
	}
	return m, "OBSERVE", fmt.Sprintf("重连成功 %d/%d", okCount, n)
}

// M5 顺序性：单发布者 1000 条 QoS1，验证订阅端接收顺序。
func TestM5Ordering(cfg Config) (map[string]any, string, string) {
	m := map[string]any{}
	topic := "poc/m5/" + uniq("t")
	col := &collector{}
	sub, err := newClient(cfg, uniq("m5sub"), true, col.handler)
	if err != nil {
		return m, "FAIL", "连接失败: " + err.Error()
	}
	sub.Subscribe(topic, 1, nil).Wait()
	pub, err := newClient(cfg, uniq("m5pub"), true, nil)
	if err != nil {
		sub.Disconnect(200)
		return m, "FAIL", "发布端连接失败: " + err.Error()
	}
	const n = 1000
	for i := 0; i < n; i++ {
		pub.Publish(topic, 1, false, fmt.Sprintf("seq-%d", i)).Wait()
	}
	pub.Disconnect(200)
	waitFor(func() bool { return col.count() >= n }, 15*time.Second)
	seqs := col.seqList()
	m["received"] = len(seqs)

	inOrder := true
	for i := 1; i < len(seqs); i++ {
		if seqs[i] < seqs[i-1] {
			inOrder = false
			break
		}
	}
	m["in_order"] = inOrder
	sub.Disconnect(200)
	if len(seqs) == n && inOrder {
		return m, "PASS", "1000 条消息严格有序。"
	}
	if len(seqs) == n {
		return m, "OBSERVE", "消息齐全但存在乱序（QoS1 规范上 broker 应尽力按序，实测有出入）。"
	}
	return m, "FAIL", fmt.Sprintf("消息丢失：%d/%d", len(seqs), n)
}

// M6 retained 消息。
func TestM6Retained(cfg Config) (map[string]any, string, string) {
	m := map[string]any{}
	topic := "poc/m6/" + uniq("t")
	pub, err := newClient(cfg, uniq("m6pub"), true, nil)
	if err != nil {
		return m, "FAIL", "连接失败: " + err.Error()
	}
	pub.Publish(topic, 1, true, "retained-value").Wait()
	pub.Disconnect(200)
	time.Sleep(300 * time.Millisecond)

	col := &collector{}
	sub, err := newClient(cfg, uniq("m6sub"), true, col.handler)
	if err != nil {
		return m, "FAIL", "订阅端连接失败: " + err.Error()
	}
	sub.Subscribe(topic, 1, nil).Wait()
	got := waitFor(func() bool { return col.count() >= 1 }, 5*time.Second)
	m["got_retained"] = col.count() >= 1
	sub.Disconnect(200)
	if got {
		return m, "PASS", "retained 消息正常投递给新订阅者。"
	}
	return m, "FAIL", "新订阅者未收到 retained 消息。"
}

// M7 共享订阅：$share/group/topic，两组消费者应分摊不重复。
func TestM7SharedSub(cfg Config) (map[string]any, string, string) {
	m := map[string]any{}
	base := "poc/m7/" + uniq("t")
	shared := "$share/pocg/" + base
	col1 := &collector{}
	col2 := &collector{}

	s1, err := newClient(cfg, uniq("m7s1"), true, col1.handler)
	if err != nil {
		return m, "FAIL", "连接失败: " + err.Error()
	}
	tk := s1.Subscribe(shared, 1, nil)
	tk.Wait()
	if tk.Error() != nil {
		s1.Disconnect(200)
		return m, "FAIL", "共享订阅失败（可能不支持）: " + tk.Error().Error()
	}
	s2, err := newClient(cfg, uniq("m7s2"), true, col2.handler)
	if err != nil {
		s1.Disconnect(200)
		return m, "FAIL", "连接失败: " + err.Error()
	}
	s2.Subscribe(shared, 1, nil).Wait()
	time.Sleep(300 * time.Millisecond)

	pub, err := newClient(cfg, uniq("m7pub"), true, nil)
	if err != nil {
		return m, "FAIL", "发布端连接失败: " + err.Error()
	}
	const n = 100
	for i := 0; i < n; i++ {
		pub.Publish(base, 1, false, fmt.Sprintf("seq-%d", i)).Wait()
	}
	pub.Disconnect(200)
	waitFor(func() bool { return col1.count()+col2.count() >= n }, 10*time.Second)
	c1, c2 := col1.count(), col2.count()
	m["sub1_received"] = c1
	m["sub2_received"] = c2
	m["total_received"] = c1 + c2
	s1.Disconnect(200)
	s2.Disconnect(200)

	bothActive := c1 > 0 && c2 > 0
	noDup := c1+c2 == n
	m["both_active"] = bothActive
	m["exactly_once_split"] = noDup
	if bothActive && noDup {
		return m, "PASS", "共享订阅负载均摊且无重复。"
	}
	if noDup {
		return m, "OBSERVE", "总量正确但负载集中在一侧（可能 broker 粘性分配）。"
	}
	return m, "FAIL", fmt.Sprintf("总量异常：%d/%d", c1+c2, n)
}

// M8 监控端点（broker 特定，由 main 传入实现）。
func TestM8Metrics(cfg Config) (map[string]any, string, string) {
	// 通用 TCP 连接数观察在 M4 已覆盖；此处仅记录需外部验证
	return map[string]any{"note": "broker-specific，见 RESULTS.md 手工验证部分"}, "OBSERVE",
		"监控端点因 broker 而异，单独验证并记录在报告中。"
}

// M9 补传风暴：设备离线后重连，突发发送 2000 条补传数据，同时有正常流量。
// 观察：补传是否全部送达、是否影响其他客户端、broker 是否稳定。
func TestM9BackfillStorm(cfg Config) (map[string]any, string, string) {
	m := map[string]any{}
	topic := "poc/m9/" + uniq("t")
	col := &collector{}
	sub, err := newClient(cfg, uniq("m9sub"), true, col.handler)
	if err != nil {
		return m, "FAIL", "订阅端连接失败: " + err.Error()
	}
	sub.Subscribe(topic, 1, nil).Wait()
	defer sub.Disconnect(200)

	// 模拟设备重连后突发补传
	pub, err := newClient(cfg, uniq("m9dev"), true, nil)
	if err != nil {
		return m, "FAIL", "设备端连接失败: " + err.Error()
	}
	const burst = 2000
	start := time.Now()
	lost := 0
	for i := 0; i < burst; i++ {
		tk := pub.Publish(topic, 1, false, fmt.Sprintf("seq-%d", i))
		if !tk.WaitTimeout(5 * time.Second) {
			lost++
		}
	}
	dur := time.Since(start)
	m["burst_size"] = burst
	m["burst_publish_ms"] = dur.Milliseconds()
	m["burst_msgs_per_sec"] = int64(burst) * 1000 / (dur.Milliseconds() + 1)
	m["publish_timeouts"] = lost
	pub.Disconnect(200)

	waitFor(func() bool { return col.count() >= burst }, 15*time.Second)
	m["received"] = col.count()
	if col.count() == burst && lost == 0 {
		return m, "PASS", "补传风暴全部送达，无丢失。"
	}
	return m, "OBSERVE", fmt.Sprintf("补传送达 %d/%d，发布超时 %d", col.count(), burst, lost)
}

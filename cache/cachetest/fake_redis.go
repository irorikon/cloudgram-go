// Package cachetest 提供测试用的最小内存 Redis 服务端，只实现缓存包用到的命令
// （PING/GET/SET/DEL/EXISTS/SCAN/SELECT/AUTH），让缓存相关测试无需依赖外部 Redis 实例。
package cachetest

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"net"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

// FakeRedis 最小化的内存 Redis 服务端，实现 RESP2 协议中本仓库缓存所需的命令
type FakeRedis struct {
	ln    net.Listener
	done  chan struct{}
	mu    sync.Mutex
	data  map[string]fakeEntry
	conns []net.Conn
}

type fakeEntry struct {
	value  string
	expire time.Time // 零值表示永不过期
}

// Start 在随机本地端口启动服务端，返回服务实例与监听地址
func Start() (*FakeRedis, string, error) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, "", err
	}
	f := &FakeRedis{
		ln:   ln,
		done: make(chan struct{}),
		data: make(map[string]fakeEntry),
	}
	go f.serve()
	return f, ln.Addr().String(), nil
}

func (f *FakeRedis) serve() {
	for {
		conn, err := f.ln.Accept()
		if err != nil {
			return
		}
		f.mu.Lock()
		f.conns = append(f.conns, conn)
		f.mu.Unlock()
		go f.handle(conn)
	}
}

func (f *FakeRedis) handle(conn net.Conn) {
	defer conn.Close()
	reader := bufio.NewReader(conn)
	writer := bufio.NewWriter(conn)
	for {
		args, err := readCommand(reader)
		if err != nil {
			return
		}
		if _, err := writer.WriteString(f.exec(args)); err != nil {
			return
		}
		if err := writer.Flush(); err != nil {
			return
		}
	}
}

// readCommand 解析 RESP2 数组格式的请求命令（客户端发来的命令均为该格式）
func readCommand(r *bufio.Reader) ([]string, error) {
	header, err := r.ReadString('\n')
	if err != nil {
		return nil, err
	}
	header = strings.TrimRight(header, "\r\n")
	if !strings.HasPrefix(header, "*") {
		return nil, errors.New("unsupported request format")
	}
	count, err := strconv.Atoi(header[1:])
	if err != nil || count <= 0 {
		return nil, errors.New("invalid array length")
	}
	args := make([]string, 0, count)
	for i := 0; i < count; i++ {
		sizeLine, err := r.ReadString('\n')
		if err != nil {
			return nil, err
		}
		sizeLine = strings.TrimRight(sizeLine, "\r\n")
		if !strings.HasPrefix(sizeLine, "$") {
			return nil, errors.New("unsupported bulk string format")
		}
		size, err := strconv.Atoi(sizeLine[1:])
		if err != nil || size < 0 {
			return nil, errors.New("invalid bulk string length")
		}
		buf := make([]byte, size+2) // 末尾含 \r\n
		if _, err := io.ReadFull(r, buf); err != nil {
			return nil, err
		}
		args = append(args, string(buf[:size]))
	}
	return args, nil
}

func (f *FakeRedis) exec(args []string) string {
	if len(args) == 0 {
		return "-ERR empty command\r\n"
	}
	cmd := strings.ToUpper(args[0])
	f.mu.Lock()
	defer f.mu.Unlock()
	switch cmd {
	case "HELLO", "CLIENT":
		// 模拟不支持 HELLO/CLIENT 的旧版 Redis，go-redis 会自动回退到 RESP2 并忽略 CLIENT SETINFO 失败
		return "-ERR unknown command\r\n"
	case "SELECT", "AUTH":
		return "+OK\r\n"
	case "PING":
		return "+PONG\r\n"
	case "GET":
		if len(args) != 2 {
			return "-ERR wrong number of arguments\r\n"
		}
		entry, ok := f.lookup(args[1])
		if !ok {
			return "$-1\r\n"
		}
		return bulk(entry.value)
	case "SET":
		if len(args) < 3 {
			return "-ERR wrong number of arguments\r\n"
		}
		entry := fakeEntry{value: args[2]}
		for i := 3; i+1 < len(args); i++ {
			switch strings.ToUpper(args[i]) {
			case "EX":
				secs, err := strconv.Atoi(args[i+1])
				if err != nil {
					return "-ERR invalid expire time\r\n"
				}
				entry.expire = time.Now().Add(time.Duration(secs) * time.Second)
				i++
			case "PX":
				ms, err := strconv.Atoi(args[i+1])
				if err != nil {
					return "-ERR invalid expire time\r\n"
				}
				entry.expire = time.Now().Add(time.Duration(ms) * time.Millisecond)
				i++
			}
		}
		f.data[args[1]] = entry
		return "+OK\r\n"
	case "DEL":
		removed := 0
		for _, key := range args[1:] {
			if _, ok := f.lookup(key); ok {
				removed++
			}
			delete(f.data, key)
		}
		return fmt.Sprintf(":%d\r\n", removed)
	case "SCAN":
		// 仅支持单次返回全部匹配键（游标固定为 0）：足够覆盖启动清空缓存命名空间的逻辑
		return f.scan(args)
	case "EXISTS":
		count := 0
		for _, key := range args[1:] {
			if _, ok := f.lookup(key); ok {
				count++
			}
		}
		return fmt.Sprintf(":%d\r\n", count)
	default:
		return "-ERR unknown command\r\n"
	}
}

// scan 处理 SCAN cursor [MATCH pattern] [COUNT n]：忽略 COUNT 与游标分页，一次返回全部匹配键
func (f *FakeRedis) scan(args []string) string {
	pattern := "*"
	for i := 2; i+1 < len(args); i++ {
		if strings.EqualFold(args[i], "MATCH") {
			pattern = args[i+1]
			i++
		}
	}
	keys := make([]string, 0, len(f.data))
	for key, entry := range f.data {
		if !entry.expire.IsZero() && time.Now().After(entry.expire) {
			delete(f.data, key)
			continue
		}
		if globMatch(pattern, key) {
			keys = append(keys, key)
		}
	}
	sort.Strings(keys)
	var b strings.Builder
	b.WriteString("*2\r\n")
	b.WriteString(bulk("0")) // 游标固定返回 0，表示遍历结束
	fmt.Fprintf(&b, "*%d\r\n", len(keys))
	for _, key := range keys {
		b.WriteString(bulk(key))
	}
	return b.String()
}

// globMatch 简化的 glob 匹配：仅支持 * 与 ?，足以覆盖缓存前缀匹配（如 cloudgram:*）
func globMatch(pattern, s string) bool {
	pi, si := 0, 0
	star, mark := -1, 0
	for si < len(s) {
		switch {
		case pi < len(pattern) && (pattern[pi] == '?' || pattern[pi] == s[si]):
			pi++
			si++
		case pi < len(pattern) && pattern[pi] == '*':
			star = pi
			pi++
			mark = si
		case star >= 0:
			pi = star + 1
			mark++
			si = mark
		default:
			return false
		}
	}
	for pi < len(pattern) && pattern[pi] == '*' {
		pi++
	}
	return pi == len(pattern)
}

// lookup 读取未过期的键值，顺带清理已过期条目
func (f *FakeRedis) lookup(key string) (fakeEntry, bool) {
	entry, ok := f.data[key]
	if !ok {
		return fakeEntry{}, false
	}
	if !entry.expire.IsZero() && time.Now().After(entry.expire) {
		delete(f.data, key)
		return fakeEntry{}, false
	}
	return entry, true
}

func bulk(value string) string {
	return fmt.Sprintf("$%d\r\n%s\r\n", len(value), value)
}

// Keys 返回当前仍有效的所有键（按字典序），用于断言缓存写入与失效
func (f *FakeRedis) Keys() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	keys := make([]string, 0, len(f.data))
	for key := range f.data {
		if _, ok := f.lookup(key); ok {
			keys = append(keys, key)
		}
	}
	sort.Strings(keys)
	return keys
}

// TTL 返回键的剩余有效期：未设置过期时间返回 0，键不存在返回 -1
func (f *FakeRedis) TTL(key string) time.Duration {
	f.mu.Lock()
	defer f.mu.Unlock()
	entry, ok := f.lookup(key)
	if !ok {
		return -1
	}
	if entry.expire.IsZero() {
		return 0
	}
	return time.Until(entry.expire)
}

// Close 关闭监听与所有已建立的连接
func (f *FakeRedis) Close() {
	select {
	case <-f.done:
		return
	default:
	}
	close(f.done)
	_ = f.ln.Close()
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, conn := range f.conns {
		_ = conn.Close()
	}
}

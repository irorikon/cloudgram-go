package config

import (
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
	"sync"
)

// configStateMu 保护运行期可写的配置状态：配置文件路径、访客访问配置与 WebDAV 开关/挂载范围。
// 访客访问与 WebDAV 相关设置（guest / webdav 段的开关、频道与目录）在系统设置页面修改后写回 YAML 配置文件，
// 不存入数据库：多个运行环境可能共用同一个数据库，各自读取各自的配置文件，避免设置相互覆盖。
// 需要跨环境共享的数据（账户、JWT 密钥等）仍保存在数据库
var configStateMu sync.Mutex

// configFilePath 当前运行期使用的配置文件路径，由 Load / LoadOrCreate 记录
var configFilePath string

// ConfigFilePath 当前运行期使用的配置文件路径；配置不是通过文件加载时为空
func ConfigFilePath() string {
	configStateMu.Lock()
	defer configStateMu.Unlock()
	return configFilePath
}

// SetConfigFilePath 替换运行期写回配置文件的路径，返回替换前的路径。
// 用于在不重新加载配置的情况下切换写回目标（例如测试注入临时配置文件后恢复原路径）
func SetConfigFilePath(path string) string {
	configStateMu.Lock()
	defer configStateMu.Unlock()
	previous := configFilePath
	configFilePath = path
	return previous
}

// rememberConfigFile 记录运行期配置文件路径，供系统设置保存时写回配置使用
func rememberConfigFile(path string) {
	configStateMu.Lock()
	defer configStateMu.Unlock()
	configFilePath = path
}

// WebDAVEnabled 当前生效的 WebDAV 启用开关（运行期内存值）
func WebDAVEnabled() bool {
	configStateMu.Lock()
	defer configStateMu.Unlock()
	return C != nil && C.WebDAV.Enabled
}

// GuestAccess 当前生效的访客访问配置（运行期内存值副本，目录已归一化）
func GuestAccess() GuestConfig {
	configStateMu.Lock()
	defer configStateMu.Unlock()
	if C == nil {
		return GuestConfig{}
	}
	guest := C.Guest
	guest.Directory = NormalizeDirectory(guest.Directory)
	return guest
}

// WebDAVScopeSettings 当前生效的 WebDAV 挂载范围（运行期内存值，目录已归一化）
func WebDAVScopeSettings() (channelID int64, directory string) {
	configStateMu.Lock()
	defer configStateMu.Unlock()
	if C == nil {
		return 0, ""
	}
	return C.WebDAV.ChannelID, NormalizeDirectory(C.WebDAV.Directory)
}

// WebDAVPrefix 当前生效的 WebDAV 访问路径前缀（已归一化）；配置尚未加载或未配置时返回默认前缀
func WebDAVPrefix() string {
	configStateMu.Lock()
	defer configStateMu.Unlock()
	if C == nil {
		return DefaultWebDAVPrefix
	}
	if prefix := strings.TrimSpace(C.WebDAV.Prefix); prefix != "" {
		return prefix
	}
	return DefaultWebDAVPrefix
}

// IsWebDAVPath 判断请求路径是否属于 WebDAV 挂载前缀（含前缀本身及其子路径）
func IsWebDAVPath(requestPath string) bool {
	prefix := WebDAVPrefix()
	return requestPath == prefix || strings.HasPrefix(requestPath, prefix+"/")
}

// yamlFieldPatch 描述写回配置文件的一个字段：section 为顶层配置段名，key 为段内字段名，value 为已格式化好的 YAML 标量
type yamlFieldPatch struct {
	section string
	key     string
	value   string
}

func boolFieldPatch(section, key string, value bool) yamlFieldPatch {
	return yamlFieldPatch{section: section, key: key, value: strconv.FormatBool(value)}
}

func intFieldPatch(section, key string, value int64) yamlFieldPatch {
	return yamlFieldPatch{section: section, key: key, value: strconv.FormatInt(value, 10)}
}

// stringFieldPatch 字符串字段使用双引号写法，保证目录中的中文、冒号、空格等字符在 YAML 中安全
func stringFieldPatch(section, key, value string) yamlFieldPatch {
	return yamlFieldPatch{section: section, key: key, value: strconv.Quote(value)}
}

// writeConfigPatchesLocked 依次把各字段写回配置文件（调用方需持有 configStateMu）。
// 只改写目标字段的值，其余配置项、注释与键顺序保持不变
// （命令行参数覆盖得到的其它字段不会被写进文件）；
// 读写文件失败时返回错误，且不修改任何内存中的配置值
func writeConfigPatchesLocked(patches []yamlFieldPatch) error {
	if C == nil {
		return errors.New("配置尚未加载，无法保存到配置文件")
	}
	if configFilePath == "" {
		return errors.New("未找到配置文件路径，无法保存到配置文件")
	}
	data, err := os.ReadFile(configFilePath)
	if err != nil {
		return fmt.Errorf("读取配置文件 %s 失败: %w", configFilePath, err)
	}
	updated := data
	for _, patch := range patches {
		updated, err = setSectionFieldInYAML(updated, patch.section, patch.key, patch.value)
		if err != nil {
			return fmt.Errorf("更新配置文件 %s 失败: %w", configFilePath, err)
		}
	}
	if err := os.WriteFile(configFilePath, updated, 0o600); err != nil {
		return fmt.Errorf("写入配置文件 %s 失败: %w", configFilePath, err)
	}
	return nil
}

// SaveWebDAVEnabled 更新运行期 WebDAV 启用开关并写回 YAML 配置文件 webdav.enabled。
// 写文件失败时返回错误且不修改内存中的开关
func SaveWebDAVEnabled(enabled bool) error {
	configStateMu.Lock()
	defer configStateMu.Unlock()
	if err := writeConfigPatchesLocked([]yamlFieldPatch{boolFieldPatch("webdav", "enabled", enabled)}); err != nil {
		return err
	}
	C.WebDAV.Enabled = enabled
	return nil
}

// SaveGuestAccess 更新运行期访客访问配置并写回 YAML 配置文件 guest 段（enabled / channel_id / directory）。
// 访客配置属于与环境相关的设置，只保存在本地配置文件，不写入数据库；
// 频道与目录仍然引用数据库中的频道与目录记录（保存前由业务层校验其有效性）；
// 写文件失败时返回错误且不修改内存中的配置
func SaveGuestAccess(enabled bool, channelID int64, directory string) error {
	configStateMu.Lock()
	defer configStateMu.Unlock()
	if err := writeConfigPatchesLocked([]yamlFieldPatch{
		boolFieldPatch("guest", "enabled", enabled),
		intFieldPatch("guest", "channel_id", channelID),
		stringFieldPatch("guest", "directory", directory),
	}); err != nil {
		return err
	}
	C.Guest = GuestConfig{Enabled: enabled, ChannelID: channelID, Directory: directory}
	return nil
}

// SaveWebDAVScope 更新运行期 WebDAV 挂载范围并写回 YAML 配置文件 webdav 段（channel_id / directory）。
// 挂载范围属于与环境相关的设置，只保存在本地配置文件，不写入数据库；
// 写文件失败时返回错误且不修改内存中的配置
func SaveWebDAVScope(channelID int64, directory string) error {
	configStateMu.Lock()
	defer configStateMu.Unlock()
	if err := writeConfigPatchesLocked([]yamlFieldPatch{
		intFieldPatch("webdav", "channel_id", channelID),
		stringFieldPatch("webdav", "directory", directory),
	}); err != nil {
		return err
	}
	C.WebDAV.ChannelID = channelID
	C.WebDAV.Directory = directory
	return nil
}

// setSectionFieldInYAML 只替换 YAML 文本中指定顶层配置段内某字段的值，其余内容（注释、键顺序、缩进）保持原样：
//   - 没有该配置段时在文末追加一个只含该字段的配置段；
//   - 配置段存在但没有该字段时，把字段追加到段内最后一个字段之后（段内没有字段时紧跟段首行）；
//   - 配置段使用行内写法（如 guest: {enabled: true}）时返回错误，避免改错内容
func setSectionFieldInYAML(data []byte, section, key, value string) ([]byte, error) {
	text := string(data)
	newline := "\n"
	if strings.Contains(text, "\r\n") {
		newline = "\r\n"
	}
	lines := strings.Split(text, "\n")

	// 定位顶层配置段：无缩进的 "<section>:" 行（允许行尾注释）
	sectionStart := -1
	for i, line := range lines {
		raw := strings.TrimSuffix(line, "\r")
		if !strings.HasPrefix(raw, section+":") {
			continue
		}
		rest := strings.TrimSpace(strings.TrimPrefix(raw, section+":"))
		if rest != "" && !strings.HasPrefix(rest, "#") {
			return nil, fmt.Errorf("%s 段需使用块写法（\"%s:\" 后换行缩进各字段）", section, section)
		}
		sectionStart = i
		break
	}

	if sectionStart == -1 {
		trimmed := strings.TrimRight(text, "\r\n")
		var sb strings.Builder
		if trimmed != "" {
			sb.WriteString(trimmed)
			sb.WriteString(newline)
			sb.WriteString(newline)
		}
		sb.WriteString(section)
		sb.WriteString(":")
		sb.WriteString(newline)
		sb.WriteString("  ")
		sb.WriteString(key)
		sb.WriteString(": ")
		sb.WriteString(value)
		sb.WriteString(newline)
		return []byte(sb.String()), nil
	}

	// 新插入的字段沿用配置段首行的换行符（CRLF 文件补 \r）
	sectionCR := ""
	if strings.HasSuffix(lines[sectionStart], "\r") {
		sectionCR = "\r"
	}

	// 段内字段缩进：取段内首个有效行的缩进，段内没有字段时使用两个空格
	fieldIndent := "  "
	for i := sectionStart + 1; i < len(lines); i++ {
		raw := strings.TrimSuffix(lines[i], "\r")
		trimmed := strings.TrimLeft(raw, " \t")
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			continue
		}
		if len(trimmed) == len(raw) {
			break // 已回到顶层，段内没有字段
		}
		fieldIndent = raw[:len(raw)-len(trimmed)]
		break
	}

	keyPrefix := key + ":"
	lastFieldIndex := sectionStart
	for i := sectionStart + 1; i < len(lines); i++ {
		line := lines[i]
		raw := strings.TrimSuffix(line, "\r")
		cr := ""
		if len(raw) != len(line) {
			cr = "\r"
		}
		trimmed := strings.TrimLeft(raw, " \t")
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			continue
		}
		if len(trimmed) == len(raw) {
			break // 段结束
		}
		lastFieldIndex = i
		if !strings.HasPrefix(trimmed, keyPrefix) {
			continue
		}
		// 保留行尾注释，值统一按传入的 YAML 标量改写
		indent := raw[:len(raw)-len(trimmed)]
		rest := strings.TrimSpace(strings.TrimPrefix(trimmed, keyPrefix))
		lines[i] = indent + keyPrefix + " " + value + yamlTrailingComment(rest) + cr
		return []byte(strings.Join(lines, "\n")), nil
	}

	// 段内没有该字段：追加到段内最后一个字段之后（段内没有字段时紧跟段首行）
	insertAt := lastFieldIndex + 1
	lines = append(lines, "")
	copy(lines[insertAt+1:], lines[insertAt:])
	lines[insertAt] = fieldIndent + keyPrefix + " " + value + sectionCR
	return []byte(strings.Join(lines, "\n")), nil
}

// yamlTrailingComment 提取字段值后面的行尾注释（含前导空格），没有注释时返回空字符串。
// 值可能是双引号 / 单引号字符串（其中可能含有 " #"），需先跳过引号内的内容再查找注释
func yamlTrailingComment(rest string) string {
	if rest == "" {
		return ""
	}
	if quote := rest[0]; quote == '"' || quote == '\'' {
		for i := 1; i < len(rest); i++ {
			if quote == '"' && rest[i] == '\\' {
				i++
				continue
			}
			if rest[i] != quote {
				continue
			}
			tail := strings.TrimSpace(rest[i+1:])
			if strings.HasPrefix(tail, "#") {
				return " " + tail
			}
			return ""
		}
		return ""
	}
	if rest[0] == '#' {
		return " " + rest
	}
	for i := 1; i < len(rest); i++ {
		if rest[i] != '#' || (rest[i-1] != ' ' && rest[i-1] != '\t') {
			continue
		}
		return " " + rest[i:]
	}
	return ""
}

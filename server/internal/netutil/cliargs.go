package netutil

import (
	"fmt"
	"strings"
	"unicode"
)

// SplitCLIArgs splits a CLI argument string into tokens using POSIX-like quoting rules
// (supporting single quotes, double quotes, and backslash escapes) without invoking a shell.
func SplitCLIArgs(raw string) ([]string, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return nil, nil
	}

	var args []string
	var cur strings.Builder
	inToken := false
	var quote rune

	runes := []rune(s)
	for i := 0; i < len(runes); i++ {
		r := runes[i]
		if quote != 0 {
			if quote == '\'' {
				if r == '\'' {
					quote = 0
				} else {
					cur.WriteRune(r)
				}
				continue
			}
			// double quote
			if r == '\\' && i+1 < len(runes) {
				next := runes[i+1]
				if next == '"' || next == '\\' || next == '$' || next == '`' {
					cur.WriteRune(next)
					i++
					continue
				}
			}
			if r == '"' {
				quote = 0
			} else {
				cur.WriteRune(r)
			}
			continue
		}

		if unicode.IsSpace(r) {
			if inToken {
				args = append(args, cur.String())
				cur.Reset()
				inToken = false
			}
			continue
		}

		if r == '\'' || r == '"' {
			quote = r
			inToken = true
			continue
		}

		if r == '\\' && i+1 < len(runes) {
			cur.WriteRune(runes[i+1])
			i++
			inToken = true
			continue
		}

		cur.WriteRune(r)
		inToken = true
	}

	if quote != 0 {
		return nil, fmt.Errorf("未闭合的引号（%c），请检查自定义 yt-dlp 参数", quote)
	}
	if inToken {
		args = append(args, cur.String())
	}
	return args, nil
}

// disallowedYTDLPFlags prevents arbitrary OS command execution or escaping DropDock's managed workdir.
var disallowedYTDLPFlags = map[string]string{
	"--exec":                  "禁止在自定义参数中执行外部命令 (--exec)",
	"--exec-before-download":  "禁止在自定义参数中执行外部命令 (--exec-before-download)",
	"--print-to-file":         "禁止向任意路径写入文件 (--print-to-file)",
	"--config-location":       "禁止加载外部配置文件 (--config-location)",
	"--config-locations":      "禁止加载外部配置文件 (--config-locations)",
	"--batch-file":            "批量下载请直接使用页面“批量链接”模式 (--batch-file)",
	"-a":                      "批量下载请直接使用页面“批量链接”模式 (-a)",
	"-o":                      "输出路径由 DropDock 统一管理，请在“保存文件名 / 子目录”中设置 (-o)",
	"--output":                "输出路径由 DropDock 统一管理，请在“保存文件名 / 子目录”中设置 (--output)",
	"-P":                      "输出路径由 DropDock 统一管理，请在“落盘根目录 / 子目录”中设置 (-P)",
	"--paths":                 "输出路径由 DropDock 统一管理，请在“落盘根目录 / 子目录”中设置 (--paths)",
	"--alias":                 "禁止定义外部命令别名 (--alias)",
	"--plugin-dirs":           "禁止自定义插件目录 (--plugin-dirs)",
	"--update":                "请前往「系统设置 → 离线下载与工具」更新 yt-dlp (--update)",
	"-U":                      "请前往「系统设置 → 离线下载与工具」更新 yt-dlp (-U)",
}

// ParseAndValidateYTDLPArgs parses and validates user-provided extra yt-dlp CLI arguments.
func ParseAndValidateYTDLPArgs(raw string) ([]string, error) {
	args, err := SplitCLIArgs(raw)
	if err != nil {
		return nil, err
	}
	if len(args) > 40 {
		return nil, fmt.Errorf("自定义 yt-dlp 参数过多（最多 40 个参数片段）")
	}
	for _, tok := range args {
		if tok == "--" {
			return nil, fmt.Errorf("不支持在自定义参数中使用 '--' 分隔符")
		}
		flag := tok
		if idx := strings.IndexByte(flag, '='); idx > 0 {
			flag = flag[:idx]
		}
		if reason, blocked := disallowedYTDLPFlags[flag]; blocked {
			return nil, fmt.Errorf("%s", reason)
		}
		// Reject bundled short options containing blocked short flags like -ofoo or -P/tmp
		if strings.HasPrefix(flag, "-") && !strings.HasPrefix(flag, "--") && len(flag) > 2 {
			shortPrefix := flag[:2]
			if reason, blocked := disallowedYTDLPFlags[shortPrefix]; blocked {
				return nil, fmt.Errorf("%s", reason)
			}
		}
	}
	return args, nil
}

// HasCLIFlag reports whether args contains any of the specified CLI flags (exact or --flag=value form).
func HasCLIFlag(args []string, flags ...string) bool {
	for _, tok := range args {
		flag := tok
		if idx := strings.IndexByte(flag, '='); idx > 0 {
			flag = flag[:idx]
		}
		for _, want := range flags {
			if flag == want {
				return true
			}
		}
	}
	return false
}

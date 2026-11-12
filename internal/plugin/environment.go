package plugin

import (
	"os"
	"runtime"
	"sort"
	"strings"
)

// Minimal interpreter/OS environment. Credentials and application overrides must
// be explicitly requested with pass_env or supplied in manifest env.
func pluginEnvironment(parent []string, pass []string, explicit map[string]string) []string {
	key := func(name string) string {
		if runtime.GOOS == "windows" {
			return strings.ToUpper(name)
		}
		return name
	}
	allowed := map[string]bool{}
	for _, name := range []string{"PATH", "PATHEXT", "SYSTEMROOT", "WINDIR", "COMSPEC", "TEMP", "TMP", "TMPDIR", "HOME", "USERPROFILE", "APPDATA", "LOCALAPPDATA", "PROGRAMDATA", "PROGRAMFILES", "PROGRAMFILES(X86)", "COMMONPROGRAMFILES", "LANG", "LC_ALL", "TZ", "NUMBER_OF_PROCESSORS", "PROCESSOR_ARCHITECTURE"} {
		allowed[name] = true
	}
	for _, name := range pass {
		allowed[key(name)] = true
	}
	values := map[string]string{}
	for _, entry := range parent {
		name, _, ok := strings.Cut(entry, "=")
		if ok && allowed[key(name)] {
			values[key(name)] = entry
		}
	}
	values["PYTHONIOENCODING"] = "PYTHONIOENCODING=utf-8"
	for name, value := range explicit {
		values[key(name)] = name + "=" + value
	}
	keys := make([]string, 0, len(values))
	for key := range values {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	out := make([]string, 0, len(keys))
	for _, key := range keys {
		out = append(out, values[key])
	}
	return out
}
func (m *Manifest) processEnvironment() []string {
	return pluginEnvironment(os.Environ(), m.PassEnv, m.Env)
}

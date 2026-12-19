package internal

import "strings"

// UserAgent is the SDK's User-Agent, after prefix when one is set, such as "my-app/1.0".
func UserAgent(prefix string) string {
	sdk := "Limrun/Go " + PackageVersion
	if prefix = strings.TrimSpace(prefix); prefix != "" {
		return prefix + " " + sdk
	}
	return sdk
}

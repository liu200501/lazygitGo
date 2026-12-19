package app

import (
	"strings"
)

func (c *callRecorder) hasPrefix(prefix string) bool {
	for _, call := range c.all() {
		if strings.HasPrefix(call, prefix) {
			return true
		}
	}
	return false
}

package config

import (
	"testing"

	"github.com/magiconair/properties"
)

// 8080-9099 are EVA dev ports: the shipped default must stay clear of them
func TestDefaultServerPort(t *testing.T) {
	p := properties.MustLoadFile("application.properties", properties.UTF8)
	if got := p.GetString("server_port", ""); got != ":8110" {
		t.Errorf("default server_port: want :8110, got %s", got)
	}
}

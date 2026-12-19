package tools

import "testing"

func TestReadinessScope(test *testing.T) {
	for _, invalid := range []string{"", "docker", "host:", "host:docker,", "host:docker,docker", "builder:*", "host:docker:/tmp/socket", "host:exec", "../builder:docker", "builder: docker", "builder:docker\n"} {
		if _, err := ParseReadinessScope(invalid); err == nil {
			test.Errorf("accepted %q", invalid)
		}
	}
	for _, sample := range []struct {
		value          string
		docker, podman bool
	}{
		{"docker", true, false}, {"podman", false, true}, {"docker,podman", true, true}, {"podman,docker", true, true},
	} {
		scope, err := ParseReadinessScope("build-1:" + sample.value)
		if err != nil || scope.Target != "build-1" || scope.Docker != sample.docker || scope.Podman != sample.podman || scope.HostIdentity != "" {
			test.Errorf("%s: %+v %v", sample.value, scope, err)
		}
	}
}

package sandbox

import (
	"encoding/json/jsontext"
	"slices"
	"testing"
)

func TestReadinessHandshake(test *testing.T) {
	host := readinessHost{target: "expected"}
	for _, invalid := range []string{
		"", "null", `{}`,
		`{"hostIdentity":"other","queries":["docker.readiness.v1"]}`,
		`{"hostIdentity":"expected","queries":[]}`,
		`{"hostIdentity":"expected","queries":["docker.readiness.v2"]}`,
		`{"hostIdentity":"expected","queries":["docker.readiness.v1","docker.readiness.v1"]}`,
		`{"hostIdentity":"expected","queries":["docker.readiness.v1"],"url":"private"}`,
		`{"hostIdentity":"expected","queries":["docker.readiness.v1"],"queries":["podman.readiness.v1"]}`,
	} {
		if _, err := host.validateServices(&execHello{Services: jsontext.Value(invalid)}); err == nil {
			test.Fatalf("accepted %q", invalid)
		}
	}
	hello := execHello{Services: jsontext.Value(`{"hostIdentity":"expected","queries":["podman.readiness.v1","docker.readiness.v1"]}`)}
	queries, err := host.validateServices(&hello)
	if err != nil || !slices.Equal(queries, []string{"docker.readiness.v1", "podman.readiness.v1"}) {
		test.Fatalf("queries=%v error=%v", queries, err)
	}
	host.queries = queries
	hello.Services = jsontext.Value(`{"hostIdentity":"expected","queries":["docker.readiness.v1"]}`)
	if _, err := host.validateServices(&hello); err == nil {
		test.Fatal("accepted capability change after negotiation")
	}
}
